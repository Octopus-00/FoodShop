#!/bin/sh

set -eu
umask 077

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
SCRIPTS_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && /bin/pwd -P)
BACKUP_FOODSHOP="$SCRIPTS_DIR/backup-foodshop.sh"
CHECK_FOODSHOP="$SCRIPTS_DIR/check-foodshop-backup.sh"
BACKUP_STORAGE="$SCRIPTS_DIR/backup-storage.sh"
WORK=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-complete-test.XXXXXX")
BACKUP_ROOT="$WORK/backups"
STORAGE_ROOT="$WORK/storage"

cleanup() {
  status=$?
  /bin/rm -rf -- "$WORK"
  exit "$status"
}
trap cleanup 0

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

expect_failure() {
  if "$@" >/dev/null 2>&1; then
    fail "command unexpectedly succeeded: $*"
  fi
}

/bin/mkdir -p "$STORAGE_ROOT/products/répertoire espace" "$WORK/bin"
printf 'fixture\n' >"$STORAGE_ROOT/products/répertoire espace/été 東京.png"

cat >"$WORK/bin/fake-postgres-backup" <<'SH'
#!/bin/sh
set -eu
[ "$#" -eq 2 ] && [ "$1" = "--orchestrated-dump" ]
dump=$2
printf 'fake PostgreSQL custom dump\n' >"$dump.tmp"
/bin/chmod 0600 "$dump.tmp"
/bin/mv "$dump.tmp" "$dump"
hash=$(/usr/bin/shasum -a 256 "$dump" | /usr/bin/awk '{print $1}')
printf '%s  %s\n' "$hash" "${dump##*/}" >"$dump.sha256"
/bin/chmod 0600 "$dump.sha256"
SH

cat >"$WORK/bin/fake-pg-tool" <<'SH'
#!/bin/sh
case ${1:-} in
  --version) echo 'pg_dump (PostgreSQL) 17.test' ;;
  --list) [ -s "$2" ] ;;
  *)
    output=
    host= port= user= database= no_password= privileges= owner=
    for argument in "$@"; do
      case $argument in
        --file=*) output=${argument#--file=} ;;
        --host=*) host=${argument#--host=} ;;
        --port=*) port=${argument#--port=} ;;
        --username=*) user=${argument#--username=} ;;
        --dbname=*) database=${argument#--dbname=} ;;
        --no-password) no_password=1 ;;
        --no-privileges) privileges=1 ;;
        --no-owner) owner=1 ;;
      esac
    done
    [ -n "$output" ] || exit 64
    [ "$host" = 127.0.0.1 ] && [ "$port" = 5432 ] &&
      [ "$user" = foodshop_backup ] && [ "$database" = foodshop ] &&
      [ "$no_password" = 1 ] && [ "$privileges" = 1 ] && [ "$owner" = 1 ] &&
      [ "${PGCONNECT_TIMEOUT:-}" = 10 ] && [ "${PGPASSWORD+x}" != x ] || exit 64
    printf 'fake PostgreSQL custom dump\n' >"$output"
    ;;
esac
SH

cat >"$WORK/bin/mutating-storage" <<SH
#!/bin/sh
set -eu
"$BACKUP_STORAGE" "\$@"
if [ "\${1:-}" = archive ]; then
  printf 'mutation\n' >>"\$2/products/répertoire espace/été 東京.png"
fi
SH

cat >"$WORK/bin/legacy-check" <<'SH'
#!/bin/sh
echo 'status=HEALTHY'
echo 'last_backup=fake-legacy.dump'
exit 0
SH

/bin/chmod 0700 "$WORK/bin/"*

# The original B1 standalone interface remains functional and idempotent.
legacy_root="$WORK/legacy-backups"
legacy_pgpass="$WORK/backup.pgpass"
printf '127.0.0.1:5432:foodshop:foodshop_backup:test\n' >"$legacy_pgpass"
/bin/chmod 0600 "$legacy_pgpass"
legacy_output=$(FOODSHOP_BACKUP_ROOT="$legacy_root" FOODSHOP_PGPASSFILE="$legacy_pgpass" \
  FOODSHOP_DB_HOST=localhost FOODSHOP_DB_USER=ood PGPASSWORD=ignored-test-value \
  FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  "$SCRIPTS_DIR/backup-postgres.sh")
printf '%s\n' "$legacy_output" | /usr/bin/grep -q '^SUCCESS ' || fail "B1 standalone backup"
legacy_output=$(FOODSHOP_BACKUP_ROOT="$legacy_root" FOODSHOP_PGPASSFILE="$legacy_pgpass" \
  FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  "$SCRIPTS_DIR/backup-postgres.sh")
printf '%s\n' "$legacy_output" | /usr/bin/grep -q '^SKIP ' || fail "B1 standalone idempotence"
FOODSHOP_BACKUP_ROOT="$legacy_root" FOODSHOP_PGPASSFILE="$legacy_pgpass" \
  FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  "$SCRIPTS_DIR/backup-postgres.sh" --retention-dry-run >/dev/null

run_backup() {
  FOODSHOP_TESTING=1 \
  FOODSHOP_TEST_FREE_BYTES=107374182400 \
  FOODSHOP_TEST_TOTAL_BYTES=214748364800 \
  FOODSHOP_EXPECTED_DB_BYTES=1024 \
  FOODSHOP_BACKUP_ROOT="$BACKUP_ROOT" \
  FOODSHOP_STORAGE_ROOT="$STORAGE_ROOT" \
  FOODSHOP_POSTGRES_BACKUP_SCRIPT="$WORK/bin/fake-postgres-backup" \
  FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" \
  FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" \
  "$BACKUP_FOODSHOP" "$@"
}

run_check() {
  FOODSHOP_BACKUP_ROOT="$BACKUP_ROOT" \
  FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" \
  FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  FOODSHOP_LEGACY_CHECK_SCRIPT="$WORK/bin/legacy-check" \
  "$CHECK_FOODSHOP" "$@"
}

output=$(run_backup)
printf '%s\n' "$output" | /usr/bin/grep -q '^SUCCESS ' || fail "first complete backup"
set_dir=$(/usr/bin/find "$BACKUP_ROOT/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/head -n 1)
[ -n "$set_dir" ] || fail "published set missing"
[ "$(/usr/bin/stat -f '%Lp' "$BACKUP_ROOT")" = 700 ] || fail "backup root permissions"
[ "$(/usr/bin/stat -f '%Lp' "$BACKUP_ROOT/sets")" = 700 ] || fail "sets permissions"
[ "$(/usr/bin/stat -f '%Lp' "$set_dir")" = 700 ] || fail "set permissions"
[ "$(/usr/bin/stat -f '%Lp' "$BACKUP_ROOT/logs/foodshop-backup.log")" = 600 ] || fail "log permissions"
for artifact in database.dump database.dump.sha256 storage.tar storage.tar.sha256 storage.manifest.tsv metadata.json COMPLETE; do
  [ -f "$set_dir/$artifact" ] || fail "missing artifact $artifact"
  [ "$(/usr/bin/stat -f '%Lp' "$set_dir/$artifact")" = 600 ] || fail "artifact permissions $artifact"
done
[ "$(/usr/bin/find "$set_dir" -mindepth 1 -maxdepth 1 | /usr/bin/wc -l | /usr/bin/tr -d ' ')" = 7 ] || fail "unexpected set artifact"
status_output=$(run_check)
printf '%s\n' "$status_output" | /usr/bin/grep -q '^status=HEALTHY$' || fail "complete status"
printf '%s\n' "$status_output" | /usr/bin/grep -q '^backup_type=COMPLETE_SET$' || fail "complete status type"
json_output=$(run_check --json)
printf '%s\n' "$json_output" | /usr/bin/jq -e '
  .format_version == 1 and .status == "HEALTHY" and .exit_code == 0 and
  .backup.type == "COMPLETE_SET" and .backup.set_id != null and
  .backup.invalid_candidates == 0 and .restore.status == "NOT_CONFIGURED" and
  .reasons == []
' >/dev/null || fail "complete JSON status"

# Normal rerun is idempotent.
output=$(run_backup)
printf '%s\n' "$output" | /usr/bin/grep -q '^SKIP ' || fail "daily idempotence"

# Force publishes another valid set. Retention keeps only the newest current-day set.
/bin/sleep 1
output=$(run_backup --force)
printf '%s\n' "$output" | /usr/bin/grep -q '^SUCCESS ' || fail "forced complete backup"
[ "$(/usr/bin/find "$BACKUP_ROOT/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/wc -l | /usr/bin/tr -d ' ')" = 1 ] || fail "same-day retention"
template=$(/usr/bin/find "$BACKUP_ROOT/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/head -n 1)

# Global lock rejects a concurrent run.
/bin/mkdir "$BACKUP_ROOT/.foodshop-backup.lock"
printf '%s\n' "$$" >"$BACKUP_ROOT/.foodshop-backup.lock/pid"
expect_failure run_backup --force
/bin/rm -rf "$BACKUP_ROOT/.foodshop-backup.lock"

# Insufficient-space test uses explicit safe test overrides and publishes nothing.
before_count=$(/usr/bin/find "$BACKUP_ROOT/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/wc -l)
expect_failure env \
  FOODSHOP_TESTING=1 FOODSHOP_TEST_FREE_BYTES=0 FOODSHOP_TEST_TOTAL_BYTES=10737418240 \
  FOODSHOP_EXPECTED_DB_BYTES=1024 FOODSHOP_BACKUP_ROOT="$BACKUP_ROOT" \
  FOODSHOP_STORAGE_ROOT="$STORAGE_ROOT" FOODSHOP_POSTGRES_BACKUP_SCRIPT="$WORK/bin/fake-postgres-backup" \
  FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" "$BACKUP_FOODSHOP" --force
after_count=$(/usr/bin/find "$BACKUP_ROOT/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/wc -l)
[ "$before_count" = "$after_count" ] || fail "insufficient space published a set"

# A source mutation after archiving rejects the set.
before_count=$after_count
expect_failure env \
  FOODSHOP_TESTING=1 FOODSHOP_TEST_FREE_BYTES=107374182400 FOODSHOP_TEST_TOTAL_BYTES=214748364800 \
  FOODSHOP_EXPECTED_DB_BYTES=1024 FOODSHOP_BACKUP_ROOT="$BACKUP_ROOT" \
  FOODSHOP_STORAGE_ROOT="$STORAGE_ROOT" FOODSHOP_POSTGRES_BACKUP_SCRIPT="$WORK/bin/fake-postgres-backup" \
  FOODSHOP_STORAGE_BACKUP_SCRIPT="$WORK/bin/mutating-storage" FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" \
  FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" "$BACKUP_FOODSHOP" --force
after_count=$(/usr/bin/find "$BACKUP_ROOT/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/wc -l)
[ "$before_count" = "$after_count" ] || fail "unstable source published a set"

# Restore the source fixture for subsequent valid-set retention checks.
printf 'fixture\n' >"$STORAGE_ROOT/products/répertoire espace/été 東京.png"

clone_set() {
  stamp=$1
  destination="$BACKUP_ROOT/sets/foodshop-$stamp"
  /bin/cp -R "$template" "$destination"
  /usr/bin/jq --arg id "foodshop-$stamp" '.set_id = $id' "$destination/metadata.json" >"$destination/metadata.json.tmp"
  /bin/mv "$destination/metadata.json.tmp" "$destination/metadata.json"
  /bin/chmod 0700 "$destination"
  /bin/chmod 0600 "$destination"/*
}

same_day_old="$(/bin/date '+%Y%m%d')-000000"
yesterday=$(/bin/date -v-1d '+%Y%m%d-120000')
weekly=$(/bin/date -v-8d '+%Y%m%d-120000')
monthly=$(/bin/date -v-40d '+%Y%m%d-120000')
expired=$(/bin/date -v-500d '+%Y%m%d-120000')
clone_set "$same_day_old"
clone_set "$yesterday"
clone_set "$weekly"
clone_set "$monthly"
clone_set "$expired"
/bin/mkdir "$BACKUP_ROOT/sets/foreign-directory"
/bin/mkdir "$BACKUP_ROOT/sets/foodshop-20000101-000000"
printf 'incomplete\n' >"$BACKUP_ROOT/sets/foodshop-20000101-000000/foreign"

retention=$(run_backup --retention-dry-run)
printf '%s\n' "$retention" | /usr/bin/grep -q "DELETE foodshop-$same_day_old" || fail "daily union deletion"
printf '%s\n' "$retention" | /usr/bin/grep -q "KEEP foodshop-$yesterday" || fail "daily retention"
printf '%s\n' "$retention" | /usr/bin/grep -q "KEEP foodshop-$weekly" || fail "weekly retention"
printf '%s\n' "$retention" | /usr/bin/grep -q "KEEP foodshop-$monthly" || fail "monthly retention"
printf '%s\n' "$retention" | /usr/bin/grep -q "DELETE foodshop-$expired" || fail "expired retention"
[ -d "$BACKUP_ROOT/sets/foreign-directory" ] || fail "foreign directory removed"
[ -d "$BACKUP_ROOT/sets/foodshop-20000101-000000" ] || fail "incomplete set removed"

# JSON health contract keeps stable reasons and matches exit codes at both thresholds.
make_status_root() {
  status_root=$1
  status_stamp=$2
  /bin/mkdir -p "$status_root/sets"
  status_set="$status_root/sets/foodshop-$status_stamp"
  /bin/cp -R "$template" "$status_set"
  /usr/bin/jq --arg id "foodshop-$status_stamp" '.set_id = $id' \
    "$status_set/metadata.json" >"$status_set/metadata.json.tmp"
  /bin/mv "$status_set/metadata.json.tmp" "$status_set/metadata.json"
  /bin/chmod 0700 "$status_root" "$status_root/sets" "$status_set"
  /bin/chmod 0600 "$status_set"/*
}

warning_root="$WORK/status-warning"
warning_stamp=$(/bin/date -v-25H '+%Y%m%d-%H%M%S')
make_status_root "$warning_root" "$warning_stamp"
set +e
warning_json=$(FOODSHOP_BACKUP_ROOT="$warning_root" FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" \
  FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" "$CHECK_FOODSHOP" --json)
warning_status=$?
set -e
[ "$warning_status" -eq 1 ] || fail "JSON WARNING exit"
printf '%s\n' "$warning_json" | /usr/bin/jq -e '
  .status == "WARNING" and .exit_code == 1 and .reasons == ["backup_stale_warning"]
' >/dev/null || fail "JSON WARNING contract"

critical_root="$WORK/status-critical"
critical_stamp=$(/bin/date -v-37H '+%Y%m%d-%H%M%S')
make_status_root "$critical_root" "$critical_stamp"
set +e
critical_json=$(FOODSHOP_BACKUP_ROOT="$critical_root" FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" \
  FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" "$CHECK_FOODSHOP" --json)
critical_status=$?
set -e
[ "$critical_status" -eq 2 ] || fail "JSON CRITICAL exit"
printf '%s\n' "$critical_json" | /usr/bin/jq -e '
  .status == "CRITICAL" and .exit_code == 2 and .reasons == ["backup_stale_critical"]
' >/dev/null || fail "JSON CRITICAL contract"

# Linux capture contract publishes a v2 UTC ID and its reconstruction metadata.
v2_root="$WORK/v2-backups"
FOODSHOP_TESTING=1 FOODSHOP_TEST_FREE_BYTES=107374182400 FOODSHOP_TEST_TOTAL_BYTES=214748364800 \
FOODSHOP_EXPECTED_DB_BYTES=1024 FOODSHOP_BACKUP_ROOT="$v2_root" FOODSHOP_STORAGE_ROOT="$STORAGE_ROOT" \
FOODSHOP_POSTGRES_BACKUP_SCRIPT="$WORK/bin/fake-postgres-backup" FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" \
FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" FOODSHOP_PG_DUMP="$WORK/bin/fake-pg-tool" \
FOODSHOP_BACKUP_ID_V2=1 FOODSHOP_SKIP_LOCAL_GFS_RETENTION=1 FOODSHOP_RELEASE_ID=0123456789abcdef \
FOODSHOP_MIGRATION_TERMINAL=077 FOODSHOP_TAR_VERSION=bsdtar-test FOODSHOP_RESTIC_VERSION=restic-test \
  "$BACKUP_FOODSHOP" --force >/dev/null
v2_set=$(/usr/bin/find "$v2_root/sets" -maxdepth 1 -type d -name 'foodshop-*' | /usr/bin/head -n 1)
printf '%s\n' "${v2_set##*/}" | /usr/bin/grep -Eq '^foodshop-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{16}$' || fail "v2 backup ID"
/usr/bin/jq -e '.format_version == 2 and .schema_version == 2 and
  .release_id == "0123456789abcdef" and .migration_terminal == "077" and
  .tar_version == "bsdtar-test" and .restic_version == "restic-test"' \
  "$v2_set/metadata.json" >/dev/null || fail "v2 metadata"
FOODSHOP_BACKUP_ROOT="$v2_root" FOODSHOP_STORAGE_BACKUP_SCRIPT="$BACKUP_STORAGE" \
  FOODSHOP_PG_RESTORE="$WORK/bin/fake-pg-tool" FOODSHOP_LEGACY_CHECK_SCRIPT="$WORK/bin/legacy-check" \
  "$CHECK_FOODSHOP" >/dev/null || fail "v2 health check"

echo "PASS backup-foodshop-test"
