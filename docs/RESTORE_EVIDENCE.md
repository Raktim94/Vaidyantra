# Backup and restore evidence

Scope: the synthetic demo PostgreSQL database only. Attachments are not covered, because no attachment store exists yet.

## What was run

Environment: a Linux workstation, not the LOQ runner. PostgreSQL 18.6 server and client tools from a local runtime on the scratch port 55477, cluster initialised fresh for this batch. Synthetic data only.

1. `scripts/check.sh` on a fresh database (commit `f0aede2`). Its output is in the evidence file.
2. The staff demo server was started on that database and a synthetic visit was booked, checked in, handed off and signed by the demo doctor, through the public staff API (`scripts/` was not used for this step). This gives the restore check a real `visit_notes` row. The check itself does not depend on this seed.
3. `DATABASE_URL=<demo db> bash scripts/backup.sh`
4. `DATABASE_URL=<server admin url> bash scripts/restore-check.sh`
5. Negative tests of the restore check, to confirm that it fails when it should:
   - a dump with one byte changed: checksum mismatch, exit 1;
   - a recorded row count changed by one: `FAIL: rows visit_notes`, exit 1;
   - after each run, no `restore_check_*` database was left on the server.

## Observed results (single run each, 13 December 2026)

| Step | Result |
| --- | --- |
| Backup | Exit 0. Dump 233,422 bytes. **Backup seconds: 0.08** |
| Checksum | `ok` |
| Restore into a scratch database | Exit 0, no errors. **Restore seconds: 0.13** |
| Row counts (restored = recorded) | appointments 20, patients 127, visit_notes 1, catalogue_import_batches 3, catalogue_import_rows 8, staff_accounts 10, staff_reception_audit 45 |
| Links | 0 orphans: appointments to patients, visit_notes to appointments, catalogue_import_rows to batches, staff_reception_audit to staff_accounts |
| Negative test: changed byte | Checksum mismatch, exit 1 |
| Negative test: count mismatch | `FAIL: rows visit_notes: restored 1, recorded 2`, exit 1 |

Timings are from one run each on a small local dataset (about 20 appointments). They are not a performance benchmark and say nothing about production size.

## What the link checks do and do not show

The schema already declares these foreign keys, so PostgreSQL would reject orphan rows in a restored copy. The explicit checks confirm that the restored copy still satisfies them and fail loudly if they do not. The orphan branch of the link check was not exercised by a negative test; only the checksum and count branches were.

## Not claimed

- No recovery point objective (RPO) or recovery time objective (RTO) is claimed or met. The timings above are measurements, not targets.
- No scheduled backups, off-site copy, retention policy, encryption at rest or restore drill on a separate host.
- Attachments are not covered.
- The backup records row counts before the dump. Run it while the demo is idle; otherwise the count comparison can report a change that happened between the two steps.
