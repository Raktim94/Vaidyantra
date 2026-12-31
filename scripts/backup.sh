#!/usr/bin/env bash
# Back up the synthetic demo database to a timestamped custom-format dump with a SHA-256
# checksum. The connection string is read from DATABASE_URL and is never printed.
#
# Optional: BACKUP_DIR (default: ./backups under the repo), PG_BIN (directory holding
# pg_dump and psql when they are not on PATH).
#
# Scope: the PostgreSQL database, plus uploaded attachments when FRONT_DESK_ATTACHMENT_DIR
# or FRONT_DESK_DATA_DIR says where they are.
set -euo pipefail

: "${DATABASE_URL:?Set DATABASE_URL to the demo database}"
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
backup_dir="${BACKUP_DIR:-$root/backups}"
pg_dump_bin="${PG_BIN:+$PG_BIN/}pg_dump"
psql_bin="${PG_BIN:+$PG_BIN/}psql"

mkdir -p -- "$backup_dir"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
dump="$backup_dir/vaidyantra-demo-$stamp.dump"
partial="$dump.partial"
trap 'rm -f -- "$partial"' EXIT

# Row counts are recorded so restore-check can compare them with the restored copy.
# Taken before the dump: run the backup while the demo is idle, or the comparison may
# report a change that happened between the two steps.
counts="$dump.counts"
"$psql_bin" "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -At -F $'\t' -f - > "$counts" <<'SQL'
SELECT 'patients', count(*) FROM patients
UNION ALL SELECT 'appointments', count(*) FROM appointments
UNION ALL SELECT 'visit_notes', count(*) FROM visit_notes
UNION ALL SELECT 'catalogue_import_batches', count(*) FROM catalogue_import_batches
UNION ALL SELECT 'catalogue_import_rows', count(*) FROM catalogue_import_rows
UNION ALL SELECT 'staff_accounts', count(*) FROM staff_accounts
UNION ALL SELECT 'staff_reception_audit', count(*) FROM staff_reception_audit
UNION ALL SELECT 'patient_attachments', count(*) FROM patient_attachments
UNION ALL SELECT 'attachment_versions', count(*) FROM attachment_versions
ORDER BY 1;
SQL

start=$(date +%s%N)
"$pg_dump_bin" --format=custom --no-owner --no-acl --file "$partial" "$DATABASE_URL"
end=$(date +%s%N)
mv -- "$partial" "$dump"

(cd -- "$backup_dir" && sha256sum -- "$(basename -- "$dump")" > "$(basename -- "$dump").sha256")
"${PG_BIN:+$PG_BIN/}pg_restore" --list "$dump" > /dev/null

bytes=$(wc -c < "$dump" | tr -d ' ')
attachments="${FRONT_DESK_ATTACHMENT_DIR:-${FRONT_DESK_DATA_DIR:+$FRONT_DESK_DATA_DIR/attachments}}"
if [[ -n "$attachments" && -d "$attachments" ]]; then
  files="$backup_dir/vaidyantra-demo-$stamp.attachments.tar.gz"
  tar -C "$attachments" -czf "$files" .
  (cd -- "$backup_dir" && sha256sum -- "$(basename -- "$files")" > "$(basename -- "$files").sha256")
  echo "attachments file: $files"
else
  echo "attachments: none found (set FRONT_DESK_ATTACHMENT_DIR to include them)"
fi

echo "backup file: $dump"
echo "sha256 file: $dump.sha256"
echo "bytes: $bytes"
echo "backup seconds: $(awk -v s="$start" -v e="$end" 'BEGIN { printf "%.2f", (e - s) / 1e9 }')"
