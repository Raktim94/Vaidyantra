package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Appointment waitlist (issue #39). Reception queues a patient for a day and service,
// offers a released slot to the next person in order, and records whether the person
// was told, declined, ran out of time or accepted. An invitation never holds capacity;
// accepting books through the same database capacity check as every other booking, so
// an ordinary booking and an acceptance racing for the last place produce one confirmation.
const (
	defaultOfferMinutes = 30
	maxWaitlistDays     = 90
)

type waitlistOffer struct {
	ID            int64      `json:"id"`
	Status        string     `json:"status"`
	StartsAt      time.Time  `json:"startsAt"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	DeliveredAt   *time.Time `json:"deliveredAt,omitempty"`
	AppointmentID *int       `json:"appointmentId,omitempty"`
}

type waitlistEntry struct {
	ID        int64          `json:"id"`
	PatientID int            `json:"patientId"`
	Alias     string         `json:"alias"`
	FullName  *string        `json:"fullName,omitempty"`
	Service   string         `json:"service"`
	Date      string         `json:"date"`
	Status    string         `json:"status"`
	Position  int            `json:"position"`
	CreatedAt time.Time      `json:"createdAt"`
	Offer     *waitlistOffer `json:"offer,omitempty"`
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func recordWaitlistEvent(ctx context.Context, tx pgx.Tx, r *http.Request, entry int64, offer *int64, kind string) error {
	_, err := tx.Exec(ctx, `INSERT INTO waitlist_events(entry_id, offer_id, kind, staff_id)
 VALUES ($1, $2, $3, NULLIF($4, '')::uuid)`, entry, offer, kind, requestStaffPrincipal(r).StaffID)
	return err
}

// beginWaitlistWrite opens a transaction under the booking lock and closes expired invitations.
func (a app) beginWaitlistWrite(w http.ResponseWriter, r *http.Request) (pgx.Tx, bool) {
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return nil, false
	}
	if !a.lockBooking(w, r, tx) {
		tx.Rollback(r.Context())
		return nil, false
	}
	if _, err = tx.Exec(r.Context(), "SELECT expire_waitlist_offers()"); err != nil {
		tx.Rollback(r.Context())
		databaseError(w, err)
		return nil, false
	}
	return tx, true
}

func (a app) joinWaitlist(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if !requestKey.MatchString(key) {
		problem(w, 400, "Provide a request key of 1–128 letters, digits, underscores or hyphens.")
		return
	}
	var input struct {
		PatientID int
		Service   string
		Date      string
	}
	if !decode(w, r, &input) {
		return
	}
	day, err := parseFacilityDate(input.Date, a.zone)
	if err != nil || input.PatientID < 1 || !validService(input.Service) {
		problem(w, 400, "Select a patient, a service and a date.")
		return
	}
	today, _ := parseFacilityDate(time.Now().In(a.zone).Format(time.DateOnly), a.zone)
	if day.Before(today) || day.After(today.AddDate(0, 0, maxWaitlistDays)) {
		problem(w, 400, "Choose a date from today up to "+strconv.Itoa(maxWaitlistDays)+" days ahead.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWaitlistWrite(w, r)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	var entry waitlistEntry
	err = tx.QueryRow(ctx, `SELECT id, patient_id, service, day::text, status, created_at
 FROM waitlist_entries WHERE request_key=$1`, key).
		Scan(&entry.ID, &entry.PatientID, &entry.Service, &entry.Date, &entry.Status, &entry.CreatedAt)
	if err == nil {
		if entry.PatientID != input.PatientID || entry.Service != input.Service || entry.Date != input.Date {
			problem(w, 409, "This request key was already used for different details.")
			return
		}
		respond(w, 200, entry)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var exists bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM patients WHERE id=$1)", input.PatientID).Scan(&exists); err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Patient not found.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO waitlist_entries(patient_id, service, day, request_key)
 VALUES ($1, $2, $3::text::date, $4) RETURNING id, patient_id, service, day::text, status, created_at`,
		input.PatientID, input.Service, input.Date, key).
		Scan(&entry.ID, &entry.PatientID, &entry.Service, &entry.Date, &entry.Status, &entry.CreatedAt)
	if isUniqueViolation(err) {
		problem(w, 409, "This patient is already on the waitlist for that service and day.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = recordWaitlistEvent(ctx, tx, r, entry.ID, nil, "joined"); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, entry)
}

func (a app) listWaitlist(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if _, err := parseFacilityDate(date, a.zone); err != nil {
		problem(w, 400, "Choose a facility date.")
		return
	}
	ctx := r.Context()
	if _, err := a.db.Exec(ctx, "SELECT expire_waitlist_offers()"); err != nil {
		databaseError(w, err)
		return
	}
	rows, err := a.db.Query(ctx, `
 SELECT e.id, e.patient_id, p.alias, p.full_name, e.service, e.day::text, e.status, e.created_at,
  row_number() OVER (PARTITION BY e.service ORDER BY e.created_at, e.id)::int,
  o.id, o.status, o.starts_at, o.expires_at, o.delivered_at, o.appointment_id
 FROM waitlist_entries e JOIN patients p ON p.id = e.patient_id
 LEFT JOIN waitlist_offers o ON o.entry_id = e.id AND o.status = 'offered'
 WHERE e.day = $1::text::date AND e.status IN ('waiting', 'offered')
 ORDER BY e.service, e.created_at, e.id`, date)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	list := []waitlistEntry{}
	for rows.Next() {
		var item waitlistEntry
		var oid *int64
		var ostatus *string
		var ostart, oexpires, odelivered *time.Time
		var oappt *int
		if err := rows.Scan(&item.ID, &item.PatientID, &item.Alias, &item.FullName, &item.Service, &item.Date,
			&item.Status, &item.CreatedAt, &item.Position, &oid, &ostatus, &ostart, &oexpires, &odelivered, &oappt); err != nil {
			databaseError(w, err)
			return
		}
		if oid != nil {
			item.Offer = &waitlistOffer{ID: *oid, Status: *ostatus, StartsAt: *ostart, ExpiresAt: *oexpires, DeliveredAt: odelivered, AppointmentID: oappt}
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, list)
}

// offerWaitlist invites the next person in order, skipping anyone who cannot take that time.
func (a app) offerWaitlist(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if !requestKey.MatchString(key) {
		problem(w, 400, "Provide a request key of 1–128 letters, digits, underscores or hyphens.")
		return
	}
	var input struct {
		Service   string
		LocalTime string
		Minutes   int
	}
	if !decode(w, r, &input) {
		return
	}
	start, err := time.ParseInLocation(localTimeLayout, input.LocalTime, a.zone)
	if err != nil || start.Year() < 1 || start.Format(localTimeLayout) != input.LocalTime || !validService(input.Service) {
		problem(w, 400, "Select a service and a valid appointment time.")
		return
	}
	if input.Minutes == 0 {
		input.Minutes = defaultOfferMinutes
	}
	if input.Minutes < 5 || input.Minutes > 240 {
		problem(w, 400, "Give the person 5–240 minutes to answer.")
		return
	}
	if !allowFutureVisit(w, start) {
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWaitlistWrite(w, r)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	var saved struct {
		waitlistOffer
		service string
		entry   int64
	}
	err = tx.QueryRow(ctx, `SELECT id, status, starts_at, expires_at, delivered_at, appointment_id, service, entry_id
 FROM waitlist_offers WHERE request_key=$1`, key).Scan(&saved.ID, &saved.Status, &saved.StartsAt, &saved.ExpiresAt,
		&saved.DeliveredAt, &saved.AppointmentID, &saved.service, &saved.entry)
	if err == nil {
		if saved.service != input.Service || !saved.StartsAt.Equal(start) {
			problem(w, 409, "This request key was already used for different details.")
			return
		}
		respond(w, 200, map[string]any{"entryId": saved.entry, "offer": saved.waitlistOffer})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	policy, err := loadSchedulingPolicy(ctx, tx, start.Format(time.DateOnly), a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !policy.allows(start, input.Service) {
		problem(w, 400, "Select a time on the appointment schedule.")
		return
	}
	var remaining int
	var reason string
	if err = tx.QueryRow(ctx, `SELECT remaining, reason FROM booking_capacity($1, $2, $3, 0, clock_timestamp())`,
		policy.Version, input.Service, start).Scan(&remaining, &reason); err != nil {
		databaseError(w, err)
		return
	}
	if remaining < 1 {
		problem(w, 409, "That time has no free place ("+reason+"). Offer a released time.")
		return
	}
	// Policy order is arrival order. Skip anyone already booked at that time, and anyone
	// who already had this exact time offered and did not take it.
	var entryID int64
	err = tx.QueryRow(ctx, `SELECT e.id FROM waitlist_entries e
 WHERE e.status = 'waiting' AND e.service = $1 AND e.day = $2::text::date
  AND EXISTS (SELECT 1 FROM booking_capacity($3, $1, $4, e.patient_id, clock_timestamp()) c WHERE c.remaining > 0)
  AND NOT EXISTS (SELECT 1 FROM waitlist_offers o WHERE o.entry_id = e.id AND o.service = $1 AND o.starts_at = $4)
 ORDER BY e.created_at, e.id LIMIT 1 FOR UPDATE OF e`,
		input.Service, start.Format(time.DateOnly), policy.Version, start).Scan(&entryID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Nobody waiting for that day and service can take this time.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	// The invitation can never outlive the appointment it offers.
	var offer waitlistOffer
	err = tx.QueryRow(ctx, `INSERT INTO waitlist_offers(entry_id, request_key, service, starts_at, policy_version, expires_at)
 VALUES ($1, $2, $3, $4, $5, least(clock_timestamp() + make_interval(mins => $6), $4))
 RETURNING id, status, starts_at, expires_at`, entryID, key, input.Service, start, policy.Version, input.Minutes).
		Scan(&offer.ID, &offer.Status, &offer.StartsAt, &offer.ExpiresAt)
	if isUniqueViolation(err) {
		problem(w, 409, "That time is already offered to someone. Wait for the answer or let it expire.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, "UPDATE waitlist_entries SET status='offered' WHERE id=$1", entryID); err != nil {
		databaseError(w, err)
		return
	}
	if err = recordWaitlistEvent(ctx, tx, r, entryID, &offer.ID, "offered"); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]any{"entryId": entryID, "offer": offer})
}

// closeWaitlistOffer ends a live invitation and returns the person to their original place.
func closeWaitlistOffer(ctx context.Context, tx pgx.Tx, r *http.Request, offerID, entryID int64, status string) error {
	if _, err := tx.Exec(ctx, "UPDATE waitlist_offers SET status=$2, closed_at=clock_timestamp() WHERE id=$1 AND status='offered'", offerID, status); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE waitlist_entries SET status='waiting' WHERE id=$1 AND status='offered'", entryID); err != nil {
		return err
	}
	return recordWaitlistEvent(ctx, tx, r, entryID, &offerID, status)
}

func (a app) waitlistOfferAction(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a valid invitation.")
		return
	}
	var input struct{ Action string }
	if !decode(w, r, &input) {
		return
	}
	switch input.Action {
	case "delivered", "accept", "decline", "withdraw":
	default:
		problem(w, 400, "Use delivered, accept, decline or withdraw.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWaitlistWrite(w, r)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	var o struct {
		entry     int64
		patient   int
		service   string
		start     time.Time
		version   int
		status    string
		delivered *time.Time
		appt      *int
	}
	err = tx.QueryRow(ctx, `SELECT o.entry_id, e.patient_id, o.service, o.starts_at, o.policy_version, o.status, o.delivered_at, o.appointment_id
 FROM waitlist_offers o JOIN waitlist_entries e ON e.id = o.entry_id
 WHERE o.id = $1 FOR UPDATE OF o, e`, id).
		Scan(&o.entry, &o.patient, &o.service, &o.start, &o.version, &o.status, &o.delivered, &o.appt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Invitation not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if o.status != "offered" {
		// A repeated acceptance returns the original confirmation instead of booking again.
		if input.Action == "accept" && o.status == "accepted" && o.appt != nil {
			respond(w, 200, map[string]any{"status": "accepted", "appointmentId": *o.appt})
			return
		}
		// Keep the expiry the sweep just recorded, then tell the caller why this failed.
		if err = tx.Commit(ctx); err != nil {
			databaseError(w, err)
			return
		}
		message := map[string]string{
			"expired":     "This invitation expired. The person is back in their place on the waitlist.",
			"declined":    "This invitation was already declined.",
			"unavailable": "That time was no longer free. The person is back in their place on the waitlist.",
			"withdrawn":   "This invitation was withdrawn.",
			"accepted":    "This invitation was already accepted.",
		}[o.status]
		problem(w, 409, message)
		return
	}
	switch input.Action {
	case "delivered":
		if o.delivered == nil {
			if _, err = tx.Exec(ctx, "UPDATE waitlist_offers SET delivered_at=clock_timestamp() WHERE id=$1", id); err == nil {
				err = recordWaitlistEvent(ctx, tx, r, o.entry, &id, "delivered")
			}
		}
	case "decline":
		err = closeWaitlistOffer(ctx, tx, r, id, o.entry, "declined")
	case "withdraw":
		err = closeWaitlistOffer(ctx, tx, r, id, o.entry, "withdrawn")
	case "accept":
		a.acceptWaitlistOffer(w, r, tx, id, o.entry, bookingInput{PatientID: o.patient, Service: o.service, PolicyVersion: o.version}, o.start)
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, map[string]string{"status": map[string]string{"delivered": "offered", "decline": "declined", "withdraw": "withdrawn"}[input.Action]})
}

// acceptWaitlistOffer books inside a savepoint. The invitation row is locked and re-checked
// against the database clock after the booking, so an expired invitation cannot keep a
// place, and a lost race leaves the invitation closed as unavailable, not half-accepted.
func (a app) acceptWaitlistOffer(w http.ResponseWriter, r *http.Request, tx pgx.Tx, offerID, entryID int64, input bookingInput, start time.Time) {
	ctx := r.Context()
	sp, err := tx.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	apptID, err := insertAppointment(r, sp, input, start, nil)
	lost := isUniqueViolation(err)
	if err != nil && !lost {
		sp.Rollback(ctx)
		databaseError(w, err)
		return
	}
	if !lost {
		var accepted int64
		err = sp.QueryRow(ctx, `UPDATE waitlist_offers SET status='accepted', appointment_id=$2, closed_at=clock_timestamp()
 WHERE id=$1 AND status='offered' AND expires_at > clock_timestamp() RETURNING id`, offerID, apptID).Scan(&accepted)
		if errors.Is(err, pgx.ErrNoRows) {
			lost = true // ran out of time while booking
		} else if err != nil {
			sp.Rollback(ctx)
			databaseError(w, err)
			return
		}
	}
	if lost {
		if err = sp.Rollback(ctx); err != nil {
			databaseError(w, err)
			return
		}
		var live bool
		if err = tx.QueryRow(ctx, "SELECT status = 'offered' AND expires_at > clock_timestamp() FROM waitlist_offers WHERE id=$1", offerID).Scan(&live); err != nil {
			databaseError(w, err)
			return
		}
		status, message := "expired", "This invitation expired. The person is back in their place on the waitlist."
		if live {
			status, message = "unavailable", "That time was taken before the invitation was accepted. The person is back in their place on the waitlist; book another time."
		}
		if err = closeWaitlistOffer(ctx, tx, r, offerID, entryID, status); err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		problem(w, 409, message)
		return
	}
	if err = sp.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, "UPDATE waitlist_entries SET status='booked' WHERE id=$1", entryID); err == nil {
		err = recordWaitlistEvent(ctx, tx, r, entryID, &offerID, "accepted")
	}
	var requestID string
	if err == nil {
		requestID, err = auditReceptionWrite(r, tx, "appointment.book", int64(apptID))
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, map[string]any{"status": "accepted", "appointmentId": apptID})
}

func (a app) removeWaitlistEntry(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a valid waitlist entry.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWaitlistWrite(w, r)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, "SELECT status FROM waitlist_entries WHERE id=$1 FOR UPDATE", id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Waitlist entry not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	switch status {
	case "removed":
		respond(w, 200, map[string]string{"status": "removed"})
		return
	case "booked":
		problem(w, 409, "This person was already booked from the waitlist.")
		return
	}
	var offerID *int64
	err = tx.QueryRow(ctx, "SELECT id FROM waitlist_offers WHERE entry_id=$1 AND status='offered' FOR UPDATE", id).Scan(&offerID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if offerID != nil {
		if err = closeWaitlistOffer(ctx, tx, r, *offerID, id, "withdrawn"); err != nil {
			databaseError(w, err)
			return
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE waitlist_entries SET status='removed' WHERE id=$1", id); err == nil {
		err = recordWaitlistEvent(ctx, tx, r, id, nil, "removed")
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, map[string]string{"status": "removed"})
}

func (a app) waitlistHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a valid waitlist entry.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, offer_id, kind, recorded_at FROM waitlist_events WHERE entry_id=$1 ORDER BY id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type event struct {
		ID         int64     `json:"id"`
		OfferID    *int64    `json:"offerId,omitempty"`
		Kind       string    `json:"kind"`
		RecordedAt time.Time `json:"recordedAt"`
	}
	events := []event{}
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.ID, &e.OfferID, &e.Kind, &e.RecordedAt); err != nil {
			databaseError(w, err)
			return
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, events)
}

// releasedWaitlistTimes lists future times on a day that were booked and then cancelled,
// and now have a free place with nobody currently invited. It is advice for reception;
// the offer itself still checks capacity.
func (a app) releasedWaitlistTimes(w http.ResponseWriter, r *http.Request) {
	date, service := r.URL.Query().Get("date"), r.URL.Query().Get("service")
	if _, err := parseFacilityDate(date, a.zone); err != nil || !validService(service) {
		problem(w, 400, "Select a valid date and service.")
		return
	}
	ctx := r.Context()
	if _, err := a.db.Exec(ctx, "SELECT expire_waitlist_offers()"); err != nil {
		databaseError(w, err)
		return
	}
	policy, err := loadSchedulingPolicy(ctx, a.db, date, a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	rows, err := a.db.Query(ctx, `SELECT t.starts_at FROM (
   SELECT DISTINCT a.starts_at FROM appointments a
   WHERE a.service = $1 AND a.status = 'cancelled' AND a.starts_at > clock_timestamp()
    AND (a.starts_at AT TIME ZONE $4)::date = $2::text::date
  ) t
 WHERE EXISTS (SELECT 1 FROM booking_capacity($3, $1, t.starts_at, 0, clock_timestamp()) c WHERE c.remaining > 0)
  AND NOT EXISTS (SELECT 1 FROM waitlist_offers o WHERE o.service = $1 AND o.starts_at = t.starts_at AND o.status = 'offered')
 ORDER BY t.starts_at`, service, date, policy.Version, a.zone.String())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	times := []string{}
	for rows.Next() {
		var at time.Time
		if err := rows.Scan(&at); err != nil {
			databaseError(w, err)
			return
		}
		times = append(times, at.In(a.zone).Format("15:04"))
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, times)
}
