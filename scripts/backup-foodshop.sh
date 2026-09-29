#!/bin/sh

set -eu
umask 077

PATH=/usr/bin:/bin:/usr/sbin:/sbin
TZ=Europe/Zurich
export PATH TZ

DATE=/bin/date
HOSTNAME=/bin/hostname
MKDIR=/bin/mkdir
RM=/bin/rm
STAT=${FOODSHOP_STAT:-/usr/bin/stat}
SHASUM=${FOODSHOP_SHASUM:-/usr/bin/shasum}
JQ=/usr/bin/jq
PYTHON3=/usr/bin/python3
PG_RESTORE=${FOODSHOP_PG_RESTORE:-/Applications/Postgres.app/Contents/Versions/17/bin/pg_restore}
PG_DUMP=${FOODSHOP_PG_DUMP:-/Applications/Postgres.app/Contents/Versions/17/bin/pg_dump}

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
POSTGRES_BACKUP=${FOODSHOP_POSTGRES_BACKUP_SCRIPT:-"$SCRIPT_DIR/backup-postgres.sh"}
STORAGE_BACKUP=${FOODSHOP_STORAGE_BACKUP_SCRIPT:-"$SCRIPT_DIR/backup-storage.sh"}

BACKUP_ROOT=${FOODSHOP_BACKUP_ROOT:-"$HOME/Library/Application Support/FoodShop/backups"}
SETS_DIR="$BACKUP_ROOT/sets"
LOG_DIR="$BACKUP_ROOT/logs"
LOG_FILE="$LOG_DIR/foodshop-backup.log"
LOCK_DIR="$BACKUP_ROOT/.foodshop-backup.lock"
STORAGE_ROOT=${FOODSHOP_STORAGE_ROOT:-"$HOME/Library/Application Support/FoodShop/storage"}

MODE=backup
FORCE=0
LOCK_HELD=0
STAGING_DIR=
BEFORE_MANIFEST=
AFTER_MANIFEST=
START_EPOCH=$("$DATE" '+%s')

usage() {
  echo "Usage: $0 [--force | --retention-dry-run]" >&2
  exit 64
}

case ${1:-} in
  '') ;;
  --force) FORCE=1 ;;
  --retention-dry-run) MODE=retention-dry-run ;;
  *) usage ;;
esac
[ "$#" -le 1 ] || usage

timestamp() {
  "$DATE" '+%Y-%m-%dT%H:%M:%S%z'
}

log() {
  level=$1
  shift
  printf '%s %s %s\n' "$(timestamp)" "$level" "$*" >>"$LOG_FILE"
}

prepare_directories() {
  "$MKDIR" -p "$SETS_DIR" "$LOG_DIR"
  /bin/chmod 0700 "$BACKUP_ROOT" "$SETS_DIR" "$LOG_DIR"
  : >>"$LOG_FILE"
  /bin/chmod 0600 "$LOG_FILE"
}

cleanup() {
  status=$?
  [ -z "$BEFORE_MANIFEST" ] || "$RM" -f -- "$BEFORE_MANIFEST"
  [ -z "$AFTER_MANIFEST" ] || "$RM" -f -- "$AFTER_MANIFEST"
  if [ -n "$STAGING_DIR" ] && [ -d "$STAGING_DIR" ]; then
    "$RM" -rf -- "$STAGING_DIR"
  fi
  if [ "$LOCK_HELD" -eq 1 ] && [ -d "$LOCK_DIR" ]; then
    "$RM" -f -- "$LOCK_DIR/pid" "$LOCK_DIR/started_at" "$LOCK_DIR/hostname"
    /bin/rmdir "$LOCK_DIR"
  fi
  exit "$status"
}

trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

acquire_lock() {
  if "$MKDIR" "$LOCK_DIR" 2>/dev/null; then
    LOCK_HELD=1
    printf '%s\n' "$$" >"$LOCK_DIR/pid"
    timestamp >"$LOCK_DIR/started_at"
    "$HOSTNAME" >"$LOCK_DIR/hostname"
    /bin/chmod 0700 "$LOCK_DIR"
    /bin/chmod 0600 "$LOCK_DIR/pid" "$LOCK_DIR/started_at" "$LOCK_DIR/hostname"
    return
  fi

  lock_pid=
  if [ -f "$LOCK_DIR/pid" ]; then
    IFS= read -r lock_pid <"$LOCK_DIR/pid" || lock_pid=
  fi
  case $lock_pid in
    ''|*[!0-9]*) log FAILURE "lock exists without a valid PID; manual inspection required" ;;
    *)
      if /bin/kill -0 "$lock_pid" 2>/dev/null; then
        log FAILURE "backup already running pid=$lock_pid"
      else
        log FAILURE "stale lock detected pid=$lock_pid; manual inspection required"
      fi
      ;;
  esac
  exit 75
}

strict_set_name() {
  printf '%s\n' "$1" | /usr/bin/grep -Eq '^foodshop-([0-9]{8}-[0-9]{6}|[0-9]{8}T[0-9]{6}Z-[0-9a-f]{16})$'
}

required_layout_passes() {
  set_dir=$1
  "$PYTHON3" - "$set_dir" <<'PY'
import pathlib
import sys

expected = {
    "database.dump", "database.dump.sha256", "storage.tar",
    "storage.tar.sha256", "storage.manifest.tsv", "metadata.json", "COMPLETE",
}
root = pathlib.Path(sys.argv[1])
actual = {entry.name for entry in root.iterdir()}
if actual != expected or any(not (root / name).is_file() for name in expected):
    raise SystemExit(1)
PY
}

database_sha_passes() {
  set_dir=$1
  recorded=$(/bin/cat "$set_dir/database.dump.sha256")
  computed=$("$SHASUM" -a 256 "$set_dir/database.dump" | /usr/bin/awk '{print $1}')
  [ "$recorded" = "$computed  database.dump" ]
}

metadata_passes() {
  set_dir=$1
  set_name=${2:-${set_dir##*/}}
  metadata="$set_dir/metadata.json"
  "$JQ" -e --arg set_id "$set_name" '
    (.format_version == 1 or .format_version == 2) and
    .set_id == $set_id and
    .source_stable == true and
    .database.artifact == "database.dump" and
    .storage.artifact == "storage.tar" and
    .manifest.artifact == "storage.manifest.tsv" and
    .validation.database_sha256 == "PASS" and
    .validation.pg_restore_list == "PASS" and
    .validation.storage_sha256 == "PASS" and
    .validation.storage_archive == "PASS" and
    .validation.storage_manifest == "PASS" and
    .validation.metadata_json == "PASS" and
    (if .format_version == 2 then
      .schema_version == 2 and
      (.release_id | type == "string" and length >= 7) and
      (.migration_terminal | type == "string" and length > 0) and
      (.pg_dump_version | type == "string" and length > 0) and
      (.tar_version | type == "string" and length > 0) and
      (.restic_version | type == "string" and length > 0)
    else true end)
  ' "$metadata" >/dev/null 2>&1 || return 1

  mp_database_size=$("$STAT" -f '%z' "$set_dir/database.dump")
  mp_storage_size=$("$STAT" -f '%z' "$set_dir/storage.tar")
  mp_database_sha=$("$SHASUM" -a 256 "$set_dir/database.dump" | /usr/bin/awk '{print $1}')
  mp_storage_sha=$("$SHASUM" -a 256 "$set_dir/storage.tar" | /usr/bin/awk '{print $1}')
  mp_manifest_sha=$("$SHASUM" -a 256 "$set_dir/storage.manifest.tsv" | /usr/bin/awk '{print $1}')
  mp_file_count=$(/usr/bin/awk 'END {print NR + 0}' "$set_dir/storage.manifest.tsv")
  mp_source_bytes=$(/usr/bin/awk -F '\t' '{sum += $2} END {print sum + 0}' "$set_dir/storage.manifest.tsv")

  [ "$("$JQ" -r '.database.size_bytes' "$metadata")" = "$mp_database_size" ] &&
    [ "$("$JQ" -r '.database.sha256' "$metadata")" = "$mp_database_sha" ] &&
    [ "$("$JQ" -r '.storage.size_bytes' "$metadata")" = "$mp_storage_size" ] &&
    [ "$("$JQ" -r '.storage.sha256' "$metadata")" = "$mp_storage_sha" ] &&
    [ "$("$JQ" -r '.manifest.sha256' "$metadata")" = "$mp_manifest_sha" ] &&
    [ "$("$JQ" -r '.storage_file_count' "$metadata")" = "$mp_file_count" ] &&
    [ "$("$JQ" -r '.storage_source_bytes' "$metadata")" = "$mp_source_bytes" ] &&
    [ "$("$JQ" -r '.before_manifest_sha256' "$metadata")" = "$mp_manifest_sha" ] &&
    [ "$("$JQ" -r '.after_manifest_sha256' "$metadata")" = "$mp_manifest_sha" ]
}

valid_set() {
  set_dir=$1
  [ -d "$set_dir" ] || return 1
  strict_set_name "${set_dir##*/}" || return 1
  [ -f "$set_dir/COMPLETE" ] || return 1
  required_layout_passes "$set_dir" || return 1
  metadata_passes "$set_dir" || return 1
  database_sha_passes "$set_dir" || return 1
  "$PG_RESTORE" --list "$set_dir/database.dump" >/dev/null 2>&1 || return 1
  "$STORAGE_BACKUP" validate \
    "$set_dir/storage.tar" \
    "$set_dir/storage.manifest.tsv" \
    "$set_dir/storage.tar.sha256" >/dev/null 2>&1
}

latest_valid_for_today() {
  today=$1
  found=
  for set_dir in "$SETS_DIR"/foodshop-"$today"-[0-9][0-9][0-9][0-9][0-9][0-9]; do
    [ -d "$set_dir" ] || continue
    if valid_set "$set_dir"; then
      found=$set_dir
    fi
  done
  [ -n "$found" ] || return 1
  printf '%s\n' "$found"
}

is_daily_target() {
  key=$1
  index=0
  while [ "$index" -lt 7 ]; do
    [ "$key" = "$("$DATE" -v-"${index}"d '+%Y-%m-%d')" ] && return 0
    index=$((index + 1))
  done
  return 1
}

is_weekly_target() {
  key=$1
  index=1
  while [ "$index" -le 4 ]; do
    [ "$key" = "$("$DATE" -v-"${index}"w '+%G-%V')" ] && return 0
    index=$((index + 1))
  done
  return 1
}

is_monthly_target() {
  key=$1
  index=1
  while [ "$index" -le 12 ]; do
    [ "$key" = "$("$DATE" -v1d -v-"${index}"m '+%Y-%m')" ] && return 0
    index=$((index + 1))
  done
  return 1
}

perform_retention() {
  dry_run=$1
  work=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-set-retention.XXXXXX")
  candidates="$work/candidates"
  : >"$candidates"

  for set_dir in "$SETS_DIR"/foodshop-*; do
    [ -d "$set_dir" ] || continue
    strict_set_name "${set_dir##*/}" || continue
    valid_set "$set_dir" || continue
    printf '%s\n' "$set_dir" >>"$candidates"
  done

  /usr/bin/sort -r "$candidates" -o "$candidates"
  while IFS= read -r set_dir; do
    [ -n "$set_dir" ] || continue
    base=${set_dir##*/}
    stamp=${base#foodshop-}
    civil_day=$("$DATE" -j -f '%Y%m%d-%H%M%S' "$stamp" '+%Y-%m-%d') || continue
    iso_week=$("$DATE" -j -f '%Y%m%d-%H%M%S' "$stamp" '+%G-%V') || continue
    civil_month=$("$DATE" -j -f '%Y%m%d-%H%M%S' "$stamp" '+%Y-%m') || continue
    keep=0

    if is_daily_target "$civil_day" && [ ! -e "$work/daily-$civil_day" ]; then
      : >"$work/daily-$civil_day"
      keep=1
    fi
    if is_weekly_target "$iso_week" && [ ! -e "$work/weekly-$iso_week" ]; then
      : >"$work/weekly-$iso_week"
      keep=1
    fi
    if is_monthly_target "$civil_month" && [ ! -e "$work/monthly-$civil_month" ]; then
      : >"$work/monthly-$civil_month"
      keep=1
    fi

    if [ "$keep" -eq 1 ]; then
      [ "$dry_run" -eq 1 ] && printf 'KEEP %s\n' "$base"
    elif [ "$dry_run" -eq 1 ]; then
      printf 'DELETE %s\n' "$base"
    else
      "$RM" -rf -- "$set_dir"
      log RETENTION "deleted set=$base"
    fi
  done <"$candidates"
  "$RM" -rf -- "$work"
}

probable_database_bytes() {
  if [ -n "${FOODSHOP_EXPECTED_DB_BYTES:-}" ]; then
    printf '%s\n' "$FOODSHOP_EXPECTED_DB_BYTES"
    return
  fi
  latest=
  for candidate in "$SETS_DIR"/foodshop-*/database.dump "$BACKUP_ROOT"/postgresql/dumps/foodshop-*.dump; do
    [ -f "$candidate" ] || continue
    latest=$candidate
  done
  if [ -n "$latest" ]; then
    "$STAT" -f '%z' "$latest"
  else
    printf '%s\n' 1073741824
  fi
}

check_space() {
  source_bytes=$1
  database_bytes=$(probable_database_bytes)
  case $database_bytes in ''|*[!0-9]*) return 1 ;; esac
  if [ "${FOODSHOP_TESTING:-0}" = 1 ] && [ -n "${FOODSHOP_TEST_FREE_BYTES:-}" ]; then
    free_bytes=$FOODSHOP_TEST_FREE_BYTES
    total_bytes=${FOODSHOP_TEST_TOTAL_BYTES:-10737418240}
  else
    set -- $(/bin/df -k "$SETS_DIR" | /usr/bin/awk 'NR==2 {print $2, $4}')
    total_bytes=$(( $1 * 1024 ))
    free_bytes=$(( $2 * 1024 ))
  fi
  archive_estimate=$((source_bytes + (source_bytes / 20)))
  capture_estimate=$((archive_estimate + database_bytes))
  minimum_free=$((capture_estimate + 1073741824))
  ten_percent=$((total_bytes / 10))
  [ "$free_bytes" -ge "$minimum_free" ] && [ $((free_bytes - capture_estimate)) -ge "$ten_percent" ]
}

next_set_id() {
  if [ "${FOODSHOP_BACKUP_ID_V2:-0}" = 1 ]; then
    "$PYTHON3" - <<'PY'
import datetime, secrets
stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
print(f"foodshop-{stamp}-{secrets.token_hex(8)}")
PY
    return
  fi
  attempts=0
  while [ "$attempts" -lt 5 ]; do
    candidate="foodshop-$("$DATE" '+%Y%m%d-%H%M%S')"
    if [ ! -e "$SETS_DIR/$candidate" ] && [ ! -e "$SETS_DIR/.$candidate.tmp" ]; then
      printf '%s\n' "$candidate"
      return
    fi
    /bin/sleep 1
    attempts=$((attempts + 1))
  done
  return 1
}

write_metadata() {
  set_id=$1
  set_dir=$2
  before_sha=$3
  after_sha=$4
  manifest_sha=$5
  database_sha=$6
  storage_sha=$7
  database_size=$8
  storage_size=$9
  shift 9
  file_count=$1
  source_bytes=$2
  created_at=$3
  postgres_version=$4
  "$PYTHON3" - "$set_dir/metadata.json" "$set_id" "$created_at" "$postgres_version" \
    "$database_size" "$database_sha" "$storage_size" "$storage_sha" "$manifest_sha" \
    "$file_count" "$source_bytes" "$before_sha" "$after_sha" \
    "${FOODSHOP_RELEASE_ID:-unknown}" "${FOODSHOP_MIGRATION_TERMINAL:-unknown}" \
    "${FOODSHOP_TAR_VERSION:-unknown}" "${FOODSHOP_RESTIC_VERSION:-unavailable}" <<'PY'
import json
import os
import sys

(path, set_id, created_at, postgres_version, database_size, database_sha,
 storage_size, storage_sha, manifest_sha, file_count, source_bytes,
 before_sha, after_sha, release_id, migration_terminal, tar_version, restic_version) = sys.argv[1:]
document = {
    "format_version": 2 if "T" in set_id else 1,
    "schema_version": 2 if "T" in set_id else 1,
    "set_id": set_id,
    "created_at_utc": created_at,
    "timezone": "Europe/Zurich",
    "postgres_version": os.environ.get("FOODSHOP_POSTGRES_VERSION", postgres_version),
    "pg_dump_version": postgres_version,
    "tar_version": tar_version,
    "restic_version": restic_version,
    "release_id": release_id,
    "migration_terminal": migration_terminal,
    "database": {"artifact": "database.dump", "size_bytes": int(database_size), "sha256": database_sha},
    "storage": {"artifact": "storage.tar", "size_bytes": int(storage_size), "sha256": storage_sha},
    "manifest": {"artifact": "storage.manifest.tsv", "sha256": manifest_sha},
    "storage_file_count": int(file_count),
    "storage_source_bytes": int(source_bytes),
    "before_manifest_sha256": before_sha,
    "after_manifest_sha256": after_sha,
    "source_stable": before_sha == after_sha,
    "validation": {
        "database_sha256": "PASS",
        "pg_restore_list": "PASS",
        "storage_sha256": "PASS",
        "storage_archive": "PASS",
        "storage_manifest": "PASS",
        "metadata_json": "PASS",
    },
}
temporary = path + ".tmp"
with open(temporary, "w", encoding="utf-8") as stream:
    json.dump(document, stream, ensure_ascii=False, indent=2, sort_keys=True)
    stream.write("\n")
os.chmod(temporary, 0o600)
os.replace(temporary, path)
PY
  "$JQ" -e . "$set_dir/metadata.json" >/dev/null
}

prepare_directories

if [ "$MODE" = retention-dry-run ]; then
  perform_retention 1
  exit 0
fi

acquire_lock

[ -x "$POSTGRES_BACKUP" ] && [ -x "$STORAGE_BACKUP" ] && [ -x "$PG_RESTORE" ] || {
  log FAILURE "required backup tool unavailable"
  exit 69
}
[ -d "$STORAGE_ROOT" ] || {
  log FAILURE "STORAGE_ROOT missing"
  exit 78
}

today=$("$DATE" '+%Y%m%d')
if [ "$FORCE" -eq 0 ]; then
  if existing=$(latest_valid_for_today "$today"); then
    log SKIP "valid complete set already exists set=${existing##*/}"
    printf 'SKIP %s\n' "$existing"
    exit 0
  fi
fi

set_id=$(next_set_id) || {
  log FAILURE "unable to allocate a unique set ID"
  exit 73
}
STAGING_DIR="$SETS_DIR/.$set_id.tmp"
final_dir="$SETS_DIR/$set_id"
"$MKDIR" "$STAGING_DIR"
/bin/chmod 0700 "$STAGING_DIR"

BEFORE_MANIFEST=$(/usr/bin/mktemp "${TMPDIR:-/tmp}/foodshop-storage-before.XXXXXX")
AFTER_MANIFEST=$(/usr/bin/mktemp "${TMPDIR:-/tmp}/foodshop-storage-after.XXXXXX")
"$RM" -f -- "$BEFORE_MANIFEST" "$AFTER_MANIFEST"

log START "set=$set_id"
if ! "$STORAGE_BACKUP" manifest "$STORAGE_ROOT" "$BEFORE_MANIFEST"; then
  log FAILURE "set=$set_id manifest_before=FAIL"
  exit 1
fi

source_bytes=$(/usr/bin/awk -F '\t' '{sum += $2} END {print sum + 0}' "$BEFORE_MANIFEST")
file_count=$(/usr/bin/awk 'END {print NR + 0}' "$BEFORE_MANIFEST")
if ! check_space "$source_bytes"; then
  log FAILURE "set=$set_id insufficient_space source_bytes=$source_bytes"
  exit 1
fi

if ! "$POSTGRES_BACKUP" --orchestrated-dump "$STAGING_DIR/database.dump" >/dev/null; then
  log FAILURE "set=$set_id database=FAIL"
  exit 1
fi
if ! database_sha_passes "$STAGING_DIR" || ! "$PG_RESTORE" --list "$STAGING_DIR/database.dump" >/dev/null 2>&1; then
  log FAILURE "set=$set_id database_validation=FAIL"
  exit 1
fi

if ! "$STORAGE_BACKUP" archive "$STORAGE_ROOT" "$STAGING_DIR/storage.tar" "$BEFORE_MANIFEST"; then
  log FAILURE "set=$set_id storage=FAIL"
  exit 1
fi
if ! "$STORAGE_BACKUP" manifest "$STORAGE_ROOT" "$AFTER_MANIFEST"; then
  log FAILURE "set=$set_id manifest_after=FAIL"
  exit 1
fi
if ! /usr/bin/cmp -s "$BEFORE_MANIFEST" "$AFTER_MANIFEST"; then
  log FAILURE "set=$set_id source_stable=FAIL"
  exit 1
fi

/bin/cp "$BEFORE_MANIFEST" "$STAGING_DIR/storage.manifest.tsv"
/bin/chmod 0600 "$STAGING_DIR/storage.manifest.tsv"
"$STORAGE_BACKUP" validate \
  "$STAGING_DIR/storage.tar" \
  "$STAGING_DIR/storage.manifest.tsv" \
  "$STAGING_DIR/storage.tar.sha256"

before_sha=$("$SHASUM" -a 256 "$BEFORE_MANIFEST" | /usr/bin/awk '{print $1}')
after_sha=$("$SHASUM" -a 256 "$AFTER_MANIFEST" | /usr/bin/awk '{print $1}')
manifest_sha=$("$SHASUM" -a 256 "$STAGING_DIR/storage.manifest.tsv" | /usr/bin/awk '{print $1}')
database_sha=$("$SHASUM" -a 256 "$STAGING_DIR/database.dump" | /usr/bin/awk '{print $1}')
storage_sha=$("$SHASUM" -a 256 "$STAGING_DIR/storage.tar" | /usr/bin/awk '{print $1}')
database_size=$("$STAT" -f '%z' "$STAGING_DIR/database.dump")
storage_size=$("$STAT" -f '%z' "$STAGING_DIR/storage.tar")
created_at=$("$DATE" -u '+%Y-%m-%dT%H:%M:%SZ')
postgres_version=$("$PG_DUMP" --version 2>/dev/null || "$PG_RESTORE" --version 2>/dev/null || printf 'unknown')

write_metadata "$set_id" "$STAGING_DIR" "$before_sha" "$after_sha" "$manifest_sha" \
  "$database_sha" "$storage_sha" "$database_size" "$storage_size" \
  "$file_count" "$source_bytes" "$created_at" "$postgres_version"

/usr/bin/cmp -s "$BEFORE_MANIFEST" "$AFTER_MANIFEST"
"$JQ" -e . "$STAGING_DIR/metadata.json" >/dev/null
: >"$STAGING_DIR/COMPLETE"
/bin/chmod 0600 "$STAGING_DIR"/*

if ! required_layout_passes "$STAGING_DIR" || ! metadata_passes "$STAGING_DIR" "$set_id" || \
   ! database_sha_passes "$STAGING_DIR" || \
   ! "$PG_RESTORE" --list "$STAGING_DIR/database.dump" >/dev/null 2>&1 || \
   ! "$STORAGE_BACKUP" validate "$STAGING_DIR/storage.tar" "$STAGING_DIR/storage.manifest.tsv" "$STAGING_DIR/storage.tar.sha256"; then
  log FAILURE "set=$set_id final_validation=FAIL"
  exit 1
fi

/bin/mv "$STAGING_DIR" "$final_dir"
STAGING_DIR=
duration=$(( $("$DATE" '+%s') - START_EPOCH ))
log SUCCESS "set=$set_id duration_seconds=$duration database_bytes=$database_size storage_bytes=$storage_size file_count=$file_count validation=PASS"
printf 'SUCCESS %s database_bytes=%s storage_bytes=%s file_count=%s\n' \
  "$final_dir" "$database_size" "$storage_size" "$file_count"

[ "${FOODSHOP_SKIP_LOCAL_GFS_RETENTION:-0}" = 1 ] || perform_retention 0
