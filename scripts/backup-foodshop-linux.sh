#!/bin/bash

set -Eeuo pipefail
umask 077

readonly backup_user="${FOODSHOP_BACKUP_USER:-foodshop-backup}"
readonly service_name="${FOODSHOP_SERVICE_NAME:-foodshop.service}"
readonly backup_root="${FOODSHOP_BACKUP_ROOT:-/var/backups/foodshop}"
readonly storage_root="${FOODSHOP_STORAGE_ROOT:-/var/lib/foodshop/storage}"
readonly lock_file="${FOODSHOP_OPERATIONS_LOCK:-/run/lock/foodshop/operations.lock}"
readonly release_id="${FOODSHOP_RELEASE_ID:?FOODSHOP_RELEASE_ID is required}"
readonly pgpass="${FOODSHOP_PGPASSFILE:-/etc/foodshop-backup/backup.pgpass}"
readonly restic_password="${RESTIC_PASSWORD_FILE:-/etc/foodshop-backup/restic-password}"
readonly repository_id="${FOODSHOP_REPOSITORY_ID:-foodshop-offsite}"
readonly script_dir="$(cd -- "$(dirname -- "$0")" && pwd -P)"
readonly shasum_tool="${FOODSHOP_SHASUM:-${script_dir}/lib/shasum-portable.py}"
readonly stat_tool="${FOODSHOP_STAT:-${script_dir}/lib/stat-portable.py}"
readonly capture_script="${FOODSHOP_CAPTURE_SCRIPT:-${script_dir}/backup-foodshop.sh}"

systemctl_cmd="${FOODSHOP_SYSTEMCTL:-systemctl}"
runuser_cmd="${FOODSHOP_RUNUSER:-runuser}"
flock_cmd="${FOODSHOP_FLOCK:-flock}"
psql_cmd="${FOODSHOP_PSQL:-psql}"
restic_cmd="${FOODSHOP_RESTIC:-restic}"
pg_dump_cmd="${FOODSHOP_PG_DUMP:-pg_dump}"
pg_restore_cmd="${FOODSHOP_PG_RESTORE:-pg_restore}"
service_was_active=0
restart_required=0

log() { printf '%s %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$*"; }
fail() { log "FAIL $*" >&2; exit 1; }

[[ $EUID -eq 0 || ${FOODSHOP_TESTING:-0} == 1 ]] || fail "root privileges are required"
[[ $release_id =~ ^[A-Za-z0-9][A-Za-z0-9._-]{6,127}$ ]] || fail "invalid FOODSHOP_RELEASE_ID"
[[ $repository_id =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$ ]] || fail "invalid FOODSHOP_REPOSITORY_ID"
[[ -r $pgpass ]] || fail "backup pgpass is missing or unreadable"
[[ $("$stat_tool" -f '%Lp' "$pgpass") == 600 ]] || fail "backup pgpass must have mode 0600"
[[ -n ${RESTIC_REPOSITORY:-} ]] || fail "RESTIC_REPOSITORY is required"
[[ -r $restic_password ]] || fail "RESTIC_PASSWORD_FILE is missing or unreadable"
[[ $("$stat_tool" -f '%Lp' "$restic_password") == 600 ]] || fail "RESTIC_PASSWORD_FILE must have mode 0600"
[[ -f $lock_file && ! -L $lock_file ]] || fail "operations lock is not safely provisioned"
mkdir -p -- "$backup_root/receipts"

exec 9>>"$lock_file"
"$flock_cmd" -w "${FOODSHOP_LOCK_TIMEOUT_SECONDS:-0}" 9 || fail "operations lock is busy"

run_backup_user() {
  if [[ ${FOODSHOP_TESTING:-0} == 1 && $runuser_cmd == : ]]; then "$@"; else
    "$runuser_cmd" --preserve-environment -u "$backup_user" -- "$@"
  fi
}

restart_if_needed() {
  if (( restart_required == 1 && service_was_active == 1 )); then
    "$systemctl_cmd" start "$service_name" || { log "FAIL service restart failed"; return 1; }
    restart_required=0
    log "SERVICE_RESTARTED service=$service_name"
  fi
}
cleanup() {
  local status=$?
  trap - EXIT HUP INT TERM
  restart_if_needed || status=1
  exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

if "$systemctl_cmd" is-active --quiet "$service_name"; then
  service_was_active=1
  restart_required=1
  "$systemctl_cmd" stop "$service_name"
  ! "$systemctl_cmd" is-active --quiet "$service_name" || fail "service did not stop"
  log "SERVICE_STOPPED service=$service_name"
else
  log "SERVICE_ALREADY_INACTIVE service=$service_name"
fi

export PGPASSFILE="$pgpass" PGCONNECT_TIMEOUT=10
migration_terminal=$(run_backup_user env PGPASSFILE="$pgpass" PGCONNECT_TIMEOUT=10 \
  "$psql_cmd" --no-psqlrc --set=ON_ERROR_STOP=1 --tuples-only --no-align --quiet \
  --host="${FOODSHOP_DB_HOST:-127.0.0.1}" --port="${FOODSHOP_DB_PORT:-5432}" \
  --username="${FOODSHOP_DB_USER:-foodshop_backup}" --dbname="${FOODSHOP_DB_NAME:-foodshop}" \
  --command="SELECT COALESCE(MAX(version)::text, 'none') FROM schema_migrations")
migration_terminal=${migration_terminal//$'\n'/}
[[ $migration_terminal =~ ^[A-Za-z0-9._-]+$ ]] || fail "invalid terminal migration value"
postgres_version=$(run_backup_user env PGPASSFILE="$pgpass" PGCONNECT_TIMEOUT=10 \
  "$psql_cmd" --no-psqlrc --set=ON_ERROR_STOP=1 --tuples-only --no-align --quiet \
  --host="${FOODSHOP_DB_HOST:-127.0.0.1}" --port="${FOODSHOP_DB_PORT:-5432}" \
  --username="${FOODSHOP_DB_USER:-foodshop_backup}" --dbname="${FOODSHOP_DB_NAME:-foodshop}" \
  --command="SHOW server_version")
postgres_version=${postgres_version//$'\n'/}
[[ $postgres_version =~ ^17([.]|$) ]] || fail "PostgreSQL server major version 17 is required"
pg_dump_version=$($pg_dump_cmd --version)
pg_restore_version=$($pg_restore_cmd --version)
[[ $pg_dump_version =~ PostgreSQL\)\ 17[.] ]] || fail "pg_dump major version 17 is required"
[[ $pg_restore_version =~ PostgreSQL\)\ 17[.] ]] || fail "pg_restore major version 17 is required"

tar_version=$("${FOODSHOP_BSDTAR:-bsdtar}" --version | head -n 1)
restic_version=$("$restic_cmd" version | head -n 1)
capture_output=$(run_backup_user env \
  FOODSHOP_BACKUP_ROOT="$backup_root" FOODSHOP_STORAGE_ROOT="$storage_root" \
  FOODSHOP_PGPASSFILE="$pgpass" FOODSHOP_RELEASE_ID="$release_id" \
  FOODSHOP_MIGRATION_TERMINAL="$migration_terminal" FOODSHOP_TAR_VERSION="$tar_version" \
  FOODSHOP_POSTGRES_VERSION="$postgres_version" \
  FOODSHOP_RESTIC_VERSION="$restic_version" FOODSHOP_BACKUP_ID_V2=1 \
  FOODSHOP_SKIP_LOCAL_GFS_RETENTION=1 FOODSHOP_SHASUM="$shasum_tool" \
  FOODSHOP_STAT="$stat_tool" FOODSHOP_BSDTAR="${FOODSHOP_BSDTAR:-bsdtar}" \
  FOODSHOP_PG_DUMP="$pg_dump_cmd" FOODSHOP_PG_RESTORE="$pg_restore_cmd" \
  FOODSHOP_BACKUP_DB_HOST="${FOODSHOP_DB_HOST:-127.0.0.1}" FOODSHOP_BACKUP_DB_PORT="${FOODSHOP_DB_PORT:-5432}" \
  FOODSHOP_BACKUP_DB_NAME="${FOODSHOP_DB_NAME:-foodshop}" FOODSHOP_BACKUP_DB_USER="${FOODSHOP_DB_USER:-foodshop_backup}" \
  "$capture_script" --force)
printf '%s\n' "$capture_output"
set_dir=$(printf '%s\n' "$capture_output" | awk '/^SUCCESS / {print $2}' | tail -n 1)
backup_id=$(basename -- "$set_dir")
[[ $backup_id =~ ^foodshop-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{16}$ ]] || fail "capture returned an invalid backup ID"
[[ $set_dir == "$backup_root/sets/$backup_id" && -f $set_dir/COMPLETE ]] || fail "capture did not publish the expected complete set"

restart_if_needed
trap - EXIT HUP INT TERM

restic_json=$(mktemp "$backup_root/.restic-backup.XXXXXX")
snapshots_json=
cleanup_upload_temp() {
  rm -f -- "$restic_json"
  [[ -z $snapshots_json ]] || rm -f -- "$snapshots_json"
}
trap cleanup_upload_temp EXIT
run_backup_user env RESTIC_REPOSITORY="$RESTIC_REPOSITORY" RESTIC_PASSWORD_FILE="$restic_password" \
  "$restic_cmd" backup --json --tag foodshop --tag "backup-id:$backup_id" \
  --tag "release-id:$release_id" "$set_dir" >"$restic_json"
snapshot_id=$(python3 - "$restic_json" <<'PY'
import json, sys
snapshot = ""
for line in open(sys.argv[1], encoding="utf-8"):
    event = json.loads(line)
    if event.get("message_type") == "summary": snapshot = event.get("snapshot_id", "")
if not snapshot: raise SystemExit(1)
print(snapshot)
PY
)

snapshots_json=$(mktemp "$backup_root/.restic-snapshots.XXXXXX")
run_backup_user env RESTIC_REPOSITORY="$RESTIC_REPOSITORY" RESTIC_PASSWORD_FILE="$restic_password" \
  "$restic_cmd" snapshots --json "$snapshot_id" >"$snapshots_json"
python3 - "$snapshots_json" "$snapshot_id" "$backup_id" <<'PY'
import json, pathlib, sys
items = json.load(open(sys.argv[1], encoding="utf-8"))
if len(items) != 1 or items[0].get("id") != sys.argv[2]: raise SystemExit(1)
if not any(pathlib.PurePath(p).name == sys.argv[3] for p in items[0].get("paths", [])): raise SystemExit(1)
PY
rm -f -- "$snapshots_json"
snapshots_json=

run_backup_user env RESTIC_REPOSITORY="$RESTIC_REPOSITORY" RESTIC_PASSWORD_FILE="$restic_password" \
  "$restic_cmd" check

receipt="$backup_root/receipts/$backup_id.json"
python3 - "$receipt" "$backup_id" "$snapshot_id" "$repository_id" <<'PY'
import datetime, json, os, sys
path, backup_id, snapshot_id, repository_id = sys.argv[1:]
doc = {"format_version": 1, "backup_id": backup_id, "snapshot_id": snapshot_id,
       "uploaded_at_utc": datetime.datetime.now(datetime.timezone.utc).isoformat().replace("+00:00", "Z"),
       "repository_id": repository_id, "remote_validation": "PASS", "restic_check": "PASS"}
tmp = path + ".tmp"
try:
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(doc, f, indent=2, sort_keys=True); f.write("\n")
    os.chmod(tmp, 0o600)
    os.replace(tmp, path)
finally:
    try: os.unlink(tmp)
    except FileNotFoundError: pass
PY

run_backup_user env RESTIC_REPOSITORY="$RESTIC_REPOSITORY" RESTIC_PASSWORD_FILE="$restic_password" \
  "$restic_cmd" forget --tag foodshop --group-by host --keep-daily 7 --keep-weekly 4 --keep-monthly 12 --prune

python3 - "$backup_root" "${FOODSHOP_LOCAL_COMPLETE_SETS:-2}" <<'PY'
import pathlib, re, shutil, sys
root, keep = pathlib.Path(sys.argv[1]), int(sys.argv[2])
if keep < 1: raise SystemExit("FOODSHOP_LOCAL_COMPLETE_SETS must be >= 1")
pattern = re.compile(r"^foodshop-(?:\d{8}-\d{6}|\d{8}T\d{6}Z-[0-9a-f]{16})$")
sets = sorted((p for p in (root / "sets").iterdir() if p.is_dir() and pattern.match(p.name) and (p / "COMPLETE").is_file()), reverse=True)
for old in sets[keep:]:
    if (root / "receipts" / f"{old.name}.json").is_file(): shutil.rmtree(old)
PY
log "SUCCESS backup_id=$backup_id snapshot_id=$snapshot_id"
