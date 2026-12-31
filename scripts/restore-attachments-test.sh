#!/usr/bin/env bash
# Proves restore-check.sh against real attachment data: a complete backup passes, and
# a backup with a missing archive, a missing file or a changed file fails.
# Usage: DATABASE_URL=<disposable database that the server has already migrated> bash scripts/restore-attachments-test.sh
set -euo pipefail
: "${DATABASE_URL:?Set DATABASE_URL to a disposable, already migrated database}"
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
psql_bin="${PG_BIN:+$PG_BIN/}psql"
work="$(mktemp -d)"; trap 'rm -rf -- "$work"' EXIT
att="$work/attachments"; mkdir -p "$att"
printf 'first scan' > "$att/one.pdf"; printf 'second scan' > "$att/two.png"
h() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
"$psql_bin" "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 <<SQL
INSERT INTO patients(alias) VALUES ('Demo Patient 9001') ON CONFLICT DO NOTHING;
INSERT INTO staff_accounts(issuer,subject) VALUES ('restore-test','tester') ON CONFLICT DO NOTHING;
INSERT INTO patient_attachments(facility_id,patient_id,title,content_type,size_bytes,sha256,storage_path,created_by)
SELECT (SELECT id FROM staff_facility), (SELECT id FROM patients WHERE alias='Demo Patient 9001'), t.title, t.ct, t.sz, decode(t.hx,'hex'), t.name, (SELECT id FROM staff_accounts WHERE issuer='restore-test')
FROM (VALUES ('One','application/pdf',10,'$(h "$att/one.pdf")','one.pdf'),('Two','image/png',11,'$(h "$att/two.png")','two.png')) AS t(title,ct,sz,hx,name);
SQL
export BACKUP_DIR="$work/bk" FRONT_DESK_ATTACHMENT_DIR="$att"
bash "$root/scripts/backup.sh" >/dev/null
bash "$root/scripts/restore-check.sh" | grep -E "attachments|passed"
dump="$(ls -1t "$BACKUP_DIR"/*.dump | head -1)"; arch="${dump%.dump}.attachments.tar.gz"
expect_fail() { if bash "$root/scripts/restore-check.sh" >"$work/out" 2>&1; then echo "FAIL: $1 was not detected" >&2; exit 1; fi; grep -q "$2" "$work/out" || { echo "FAIL: wrong message for $1" >&2; cat "$work/out" >&2; exit 1; }; echo "detected: $1"; }
cp "$arch" "$work/good.tgz"; cp "$arch.sha256" "$work/good.sha"
mv "$arch" "$work/hidden.tgz"; expect_fail "missing attachment archive" "no attachment archive"; mv "$work/hidden.tgz" "$arch"
rm "$work/x" 2>/dev/null || true; mkdir "$work/x"; tar -C "$work/x" -xzf "$arch"; rm "$work/x/two.png"
tar -C "$work/x" -czf "$arch" .; (cd "$BACKUP_DIR" && sha256sum "$(basename "$arch")" > "$(basename "$arch").sha256" 2>/dev/null || shasum -a 256 "$(basename "$arch")" > "$(basename "$arch").sha256")
expect_fail "missing attachment file" "missing file two.png"
printf 'tampered!!' > "$work/x/one.pdf"; printf 'second scan' > "$work/x/two.png"; tar -C "$work/x" -czf "$arch" .
(cd "$BACKUP_DIR" && { sha256sum "$(basename "$arch")" 2>/dev/null || shasum -a 256 "$(basename "$arch")"; } > "$(basename "$arch").sha256")
expect_fail "changed attachment file" "differs from its recorded"
cp "$work/good.tgz" "$arch"; printf 'not what was archived' >> "$arch"; expect_fail "corrupt archive" "checksum mismatch"
echo "restore attachment test passed"
