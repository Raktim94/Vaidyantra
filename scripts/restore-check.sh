#!/usr/bin/env bash
# Restore a demo dump into a fresh, disposable database and check it.
#
# Usage: DATABASE_URL=<admin connection to the server> bash scripts/restore-check.sh [dump]
# Without an argument the newest dump in BACKUP_DIR (default ./backups) is used.
# The connection string is never printed. The scratch database is dropped on exit.
#
# Checks: SHA-256 of the dump, restore without errors, row counts against the counts
# recorded by backup.sh, and link checks on the restored copy. Exits non-zero on any
# mismatch.
set -euo pipefail

: "${DATABASE_URL:?Set DATABASE_URL (admin rights to create a scratch database on this server)}"
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
backup_dir="${BACKUP_DIR:-$root/backups}"
pg_restore_bin="${PG_BIN:+$PG_BIN/}pg_restore"
psql_bin="${PG_BIN:+$PG_BIN/}psql"

dump="${1:-}"
if [[ -z "$dump" ]]; then
  dump="$(ls -1t -- "$backup_dir"/vaidyantra-demo-*.dump 2>/dev/null | head -n 1 || true)"
fi
[[ -n "$dump" && -f "$dump" ]] || { echo "no dump found" >&2; exit 1; }

(cd -- "$(dirname -- "$dump")" && sha256sum --check --status -- "$(basename -- "$dump").sha256") \
  || { echo "checksum mismatch for $(basename -- "$dump")" >&2; exit 1; }
echo "checksum: ok ($(basename -- "$dump"))"

# Build a URL for the scratch database: the same server and credentials, another name.
base="${DATABASE_URL%%\?*}"
query=""
[[ "$DATABASE_URL" == *\?* ]] && query="?${DATABASE_URL#*\?}"
prefix="${base%/*}"
scratch="restore_check_$(date -u +%Y%m%d%H%M%S)_$$"
restore_url="$prefix/$scratch$query"

cleanup() {
  "$psql_bin" "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS \"$scratch\" WITH (FORCE)" >/dev/null 2>&1 || true
}
trap cleanup EXIT

"$psql_bin" "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -c "CREATE DATABASE \"$scratch\""

start=$(date +%s%N)
"$pg_restore_bin" --no-owner --no-acl --exit-on-error --dbname "$restore_url" "$dump"
end=$(date +%s%N)
echo "restore seconds: $(awk -v s="$start" -v e="$end" 'BEGIN { printf "%.2f", (e - s) / 1e9 }')"

sql() { "$psql_bin" "$restore_url" -X -q -v ON_ERROR_STOP=1 -At -c "$1"; }

failures=0
fail() { echo "FAIL: $1" >&2; failures=$((failures + 1)); }

# Row counts: compare with the counts recorded at backup time.
if [[ -f "$dump.counts" ]]; then
  while IFS=$'\t' read -r table expected; do
    actual="$(sql "SELECT count(*) FROM $table")"
    if [[ "$actual" == "$expected" ]]; then
      echo "rows $table: $actual"
    else
      fail "rows $table: restored $actual, recorded $expected"
    fi
  done < "$dump.counts"
else
  fail "no recorded row counts next to the dump"
fi

# Link checks: every reference must point at an existing row.
link_check() {
  local label="$1" query="$2" orphans
  orphans="$(sql "$query")"
  if [[ "$orphans" == "0" ]]; then
    echo "links $label: 0 orphans"
  else
    fail "links $label: $orphans orphan row(s)"
  fi
}
link_check "appointments -> patients" "SELECT count(*) FROM appointments a WHERE NOT EXISTS (SELECT 1 FROM patients p WHERE p.id = a.patient_id)"
link_check "visit_notes -> appointments" "SELECT count(*) FROM visit_notes v WHERE NOT EXISTS (SELECT 1 FROM appointments a WHERE a.id = v.appointment_id)"
link_check "catalogue_import_rows -> batches" "SELECT count(*) FROM catalogue_import_rows r WHERE NOT EXISTS (SELECT 1 FROM catalogue_import_batches b WHERE b.id = r.batch_id)"
link_check "staff_reception_audit -> staff_accounts" "SELECT count(*) FROM staff_reception_audit x WHERE NOT EXISTS (SELECT 1 FROM staff_accounts s WHERE s.id = x.staff_id)"

link_check "patient_attachments -> patients" "SELECT count(*) FROM patient_attachments x WHERE NOT EXISTS (SELECT 1 FROM patients p WHERE p.id = x.patient_id)"
link_check "attachment_versions -> patient_attachments" "SELECT count(*) FROM attachment_versions v WHERE NOT EXISTS (SELECT 1 FROM patient_attachments x WHERE x.id = v.attachment_id)"

# Attachment files: every database row must have its file in the matching archive,
# with the recorded size and SHA-256. A missing archive, a missing file or a changed
# file is a failure, so an incomplete attachment backup is detected.
hash_file() { if command -v sha256sum >/dev/null 2>&1; then sha256sum -- "$1" | cut -d' ' -f1; else shasum -a 256 -- "$1" | cut -d' ' -f1; fi; }
attachment_rows="$(sql "SELECT storage_path || E'\t' || encode(sha256, 'hex') || E'\t' || size_bytes FROM (SELECT storage_path, sha256, size_bytes FROM patient_attachments UNION SELECT storage_path, sha256, size_bytes FROM attachment_versions) f ORDER BY 1")"
archive="${dump%.dump}.attachments.tar.gz"
if [[ -z "$attachment_rows" ]]; then
  echo "attachments: no attachment rows in the database"
elif [[ ! -f "$archive" ]]; then
  fail "attachments: database has $(wc -l <<<"$attachment_rows" | tr -d ' ') file reference(s) but no attachment archive was backed up"
else
  (cd -- "$(dirname -- "$archive")" && sha256sum --check --status -- "$(basename -- "$archive").sha256") \
    || fail "attachments: checksum mismatch for $(basename -- "$archive")"
  files_dir="$(mktemp -d)"
  trap 'rm -rf -- "$files_dir"; cleanup' EXIT
  tar -C "$files_dir" -xzf "$archive"
  checked=0
  while IFS=$'\t' read -r name digest size; do
    [[ -n "$name" ]] || continue
    file="$files_dir/$name"
    if [[ ! -f "$file" ]]; then
      fail "attachments: missing file $name"
    elif [[ "$(wc -c < "$file" | tr -d ' ')" != "$size" || "$(hash_file "$file")" != "$digest" ]]; then
      fail "attachments: $name differs from its recorded size or SHA-256"
    else
      checked=$((checked + 1))
    fi
  done <<<"$attachment_rows"
  echo "attachments: $checked file(s) match their recorded size and SHA-256"
fi

if (( failures > 0 )); then
  echo "restore check FAILED: $failures problem(s)" >&2
  exit 1
fi
echo "restore check passed"
