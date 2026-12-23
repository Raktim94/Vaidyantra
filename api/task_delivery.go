package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

// escalateDueTask serializes with all task changes and writes the system event
// and outbox intent atomically. An unavailable contact still gets an intent:
// delivery retries and the review queue handle that condition independently.
func (a app) escalateDueTask(ctx context.Context) (bool, error) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id int64
	var instance, recipient string
	err = tx.QueryRow(ctx, `SELECT t.id,t.instance_id::text,t.escalation_staff_id::text
 FROM work_tasks t JOIN demo_instance d ON d.id=t.instance_id
 WHERE t.status='open' AND t.due_at<=clock_timestamp() AND t.escalated_at IS NULL AND t.escalation_staff_id IS NOT NULL
 ORDER BY t.due_at,t.id FOR UPDATE OF t SKIP LOCKED LIMIT 1`).Scan(&id, &instance, &recipient)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var version int
	err = tx.QueryRow(ctx, `UPDATE work_tasks SET escalated_at=clock_timestamp(),version=version+1 WHERE id=$1 RETURNING version`, id).Scan(&version)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO work_task_events(task_id,version,action,actor_staff_id,target_staff_id,instance_id,request_key) VALUES($1,$2,'automatically_escalated',NULL,$3::uuid,$4::uuid,$5)`, id, version, recipient, instance, fmt.Sprintf("timer:%d:%d", id, version))
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO task_notifications(task_id,task_version,recipient_staff_id,purpose,instance_id) VALUES($1,$2,$3::uuid,'escalated',$4::uuid)`, id, version, recipient, instance)
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// deliverTaskInbox performs one transactional in-app delivery. Locking the
// task before its intent matches task mutations, so a withdrawn offer cannot
// be delivered after the withdrawal commits. Multiple workers may run safely.
// Prefer the oldest eligible intent to prevent a busy low-ID task from
// indefinitely delaying notifications for other tasks.
func (a app) deliverTaskInbox(ctx context.Context) (bool, error) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var taskID int64
	err = tx.QueryRow(ctx, `SELECT t.id FROM work_tasks t JOIN demo_instance d ON d.id=t.instance_id
	 WHERE t.status='open' AND EXISTS (SELECT 1 FROM task_notifications n WHERE n.task_id=t.id AND n.state IN ('queued','sent')
 AND (n.attempts=0 OR n.updated_at <= clock_timestamp()-interval '30 seconds'))
	 ORDER BY (SELECT min(n.updated_at) FROM task_notifications n
	   WHERE n.task_id=t.id AND n.state IN ('queued','sent')
	   AND (n.attempts=0 OR n.updated_at <= clock_timestamp()-interval '30 seconds')), t.id
	 FOR UPDATE OF t SKIP LOCKED LIMIT 1`).Scan(&taskID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var id int64
	var recipient, previousState string
	var attempts, cycle int
	err = tx.QueryRow(ctx, `SELECT id,recipient_staff_id::text,attempts,review_cycle,state FROM task_notifications
	 WHERE task_id=$1 AND state IN ('queued','sent') AND (attempts=0 OR updated_at <= clock_timestamp()-interval '30 seconds')
	 ORDER BY updated_at,id FOR UPDATE LIMIT 1`, taskID).Scan(&id, &recipient, &attempts, &cycle, &previousState)
	// The task selection can see an older statement snapshot while another
	// worker finishes its last eligible notification. Recheck after locking.
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	available, err := eligibleReceiver(ctx, tx, recipient)
	if err != nil {
		return false, err
	}
	outcome, state := "delivered", "delivered"
	if !available {
		outcome = "unavailable"
		attempts++
		state = previousState
		if attempts >= maxNotificationAttempts {
			state = "review"
		}
	}
	attemptNumber := attempts + 1
	if !available {
		attemptNumber = attempts
	}
	_, err = tx.Exec(ctx, `INSERT INTO task_inbox_delivery_attempts(intent_id,review_cycle,attempt,outcome) VALUES($1,$2,$3,$4)`, id, cycle, attemptNumber, outcome)
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE task_notifications SET state=$2,attempts=$3,updated_at=clock_timestamp() WHERE id=$1`, id, state, attempts)
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (a app) runTaskInboxWorker(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for i := 0; i < 50; i++ {
				operation, cancel := context.WithTimeout(ctx, 5*time.Second)
				processed, err := a.escalateDueTask(operation)
				cancel()
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("task escalation worker: %v", err)
					}
					break
				}
				if !processed {
					break
				}
			}
			// Bound each pass so a backlog cannot monopolize the database pool.
			for i := 0; i < 50; i++ {
				operation, cancel := context.WithTimeout(ctx, 5*time.Second)
				processed, err := a.deliverTaskInbox(operation)
				cancel()
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("task inbox worker: %v", err)
					}
					break
				}
				if !processed {
					break
				}
			}
		}
	}
}
