#!/bin/bash
set -Eeuo pipefail
umask 077

scripts_dir=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
target="$scripts_dir/backup-foodshop-linux.sh"
work=$(mktemp -d "${TMPDIR:-/tmp}/foodshop-linux-backup-test.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/bin" "$work/storage" "$work/backups" "$work/lock"
: >"$work/lock/operations.lock"
printf 'x\n' >"$work/storage/file"
printf 'pg\n' >"$work/backup.pgpass"
printf 'restic\n' >"$work/restic-password"
chmod 0600 "$work/backup.pgpass" "$work/restic-password"

cat >"$work/bin/systemctl" <<'SH'
#!/bin/bash
state=${FOODSHOP_TEST_SERVICE_STATE:?}
case $1 in
  is-active) [[ $(cat "$state") == active ]] ;;
  stop) echo inactive >"$state"; echo stop >>"$state.log" ;;
  start) echo active >"$state"; echo start >>"$state.log" ;;
  *) exit 64 ;;
esac
SH
cat >"$work/bin/psql" <<'SH'
#!/bin/sh
case "$*" in
  *'SHOW server_version'*) echo 17.6 ;;
  *) echo 077 ;;
esac
SH
cat >"$work/bin/pg-tool" <<'SH'
#!/bin/sh
echo 'pg tool (PostgreSQL) 17.6'
SH
cat >"$work/bin/bsdtar" <<'SH'
#!/bin/sh
echo 'bsdtar 3.test'
SH
cat >"$work/bin/capture" <<'SH'
#!/bin/bash
[[ ${FOODSHOP_TEST_CAPTURE_FAIL:-0} == 0 ]] || exit 42
id=foodshop-20260929T120000Z-0123456789abcdef
dir="$FOODSHOP_BACKUP_ROOT/sets/$id"
mkdir -p "$dir"; : >"$dir/COMPLETE"
echo "SUCCESS $dir database_bytes=1 storage_bytes=1 file_count=1"
SH
cat >"$work/bin/restic" <<'SH'
#!/bin/bash
printf '%s\n' "$*" >>"$FOODSHOP_TEST_RESTIC_LOG"
case $1 in
  version) echo 'restic 0.test' ;;
  backup)
    [[ ${FOODSHOP_TEST_RESTIC_FAIL:-} != backup ]] || exit 42
    echo '{"message_type":"summary","snapshot_id":"abcdef1234567890"}'
    ;;
  snapshots)
    [[ ${FOODSHOP_TEST_RESTIC_FAIL:-} != snapshots ]] || exit 43
    echo '[{"id":"abcdef1234567890","paths":["/tmp/foodshop-20260929T120000Z-0123456789abcdef"]}]'
    ;;
  check)
    [[ ${FOODSHOP_TEST_RESTIC_FAIL:-} != check ]] || exit 44
    ;;
  forget)
    [[ -f "$FOODSHOP_BACKUP_ROOT/receipts/foodshop-20260929T120000Z-0123456789abcdef.json" ]]
    ;;
  *) exit 64 ;;
esac
SH
cat >"$work/bin/flock" <<'SH'
#!/bin/sh
[ "${FOODSHOP_TEST_LOCK_BUSY:-0}" = 0 ]
SH
chmod 0700 "$work/bin/"*

run_target() {
  FOODSHOP_TESTING=1 FOODSHOP_RUNUSER=: FOODSHOP_SYSTEMCTL="$work/bin/systemctl" \
  FOODSHOP_TEST_SERVICE_STATE="$work/service-state" FOODSHOP_CAPTURE_SCRIPT="$work/bin/capture" \
  FOODSHOP_FLOCK="$work/bin/flock" \
  FOODSHOP_PSQL="$work/bin/psql" FOODSHOP_BSDTAR="$work/bin/bsdtar" \
  FOODSHOP_PG_DUMP="$work/bin/pg-tool" FOODSHOP_PG_RESTORE="$work/bin/pg-tool" \
  FOODSHOP_RESTIC="$work/bin/restic" FOODSHOP_BACKUP_ROOT="$work/backups" \
  FOODSHOP_STORAGE_ROOT="$work/storage" FOODSHOP_OPERATIONS_LOCK="$work/lock/operations.lock" \
  FOODSHOP_TEST_RESTIC_LOG="$work/restic.log" \
  FOODSHOP_PGPASSFILE="$work/backup.pgpass" RESTIC_PASSWORD_FILE="$work/restic-password" \
  RESTIC_REPOSITORY="test:repo" FOODSHOP_RELEASE_ID=0123456789abcdef \
  "$target"
}

# A failed capture always restarts a service that was active.
echo active >"$work/service-state"
if FOODSHOP_TEST_CAPTURE_FAIL=1 run_target >/dev/null 2>&1; then exit 1; fi
[[ $(cat "$work/service-state") == active ]]
grep -q '^stop$' "$work/service-state.log"
grep -q '^start$' "$work/service-state.log"

# A service initially inactive remains inactive after a successful backup.
: >"$work/service-state.log"; echo inactive >"$work/service-state"
run_target >/dev/null
[[ $(cat "$work/service-state") == inactive ]]
[[ ! -s "$work/service-state.log" ]]
[[ -f "$work/backups/receipts/foodshop-20260929T120000Z-0123456789abcdef.json" ]]
grep -q '^forget --tag foodshop --group-by host --keep-daily 7 --keep-weekly 4 --keep-monthly 12 --prune$' "$work/restic.log"

# Upload, remote lookup/check and receipt failures must never reach forget/prune.
forget_count() { grep -c '^forget ' "$work/restic.log" || true; }
for failure in backup snapshots check; do
  before=$(forget_count)
  if FOODSHOP_TEST_RESTIC_FAIL=$failure run_target >/dev/null 2>&1; then exit 1; fi
  [[ $(forget_count) == "$before" ]]
done
receipt="$work/backups/receipts/foodshop-20260929T120000Z-0123456789abcdef.json"
rm -f "$receipt"
mkdir "$receipt"
before=$(forget_count)
if run_target >/dev/null 2>&1; then exit 1; fi
[[ $(forget_count) == "$before" ]]
rmdir "$receipt"

# A concurrent holder makes the explicit zero-timeout lock fail.
if FOODSHOP_TEST_LOCK_BUSY=1 run_target >/dev/null 2>&1; then exit 1; fi

echo 'PASS backup-foodshop-linux-test'
