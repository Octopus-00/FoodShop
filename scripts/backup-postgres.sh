#!/bin/sh

set -eu
umask 077

PATH=/usr/bin:/bin:/usr/sbin:/sbin
TZ=Europe/Zurich
export PATH TZ

PG_DUMP=${FOODSHOP_PG_DUMP:-/Applications/Postgres.app/Contents/Versions/17/bin/pg_dump}
PG_RESTORE=${FOODSHOP_PG_RESTORE:-/Applications/Postgres.app/Contents/Versions/17/bin/pg_restore}
SHASUM=${FOODSHOP_SHASUM:-/usr/bin/shasum}
DATE=/bin/date
HOSTNAME=/bin/hostname
MKDIR=/bin/mkdir
MV=/bin/mv
RM=/bin/rm
STAT=${FOODSHOP_STAT:-/usr/bin/stat}

BACKUP_ROOT=${FOODSHOP_BACKUP_ROOT:-"$HOME/Library/Application Support/FoodShop/backups"}
DUMP_DIR="$BACKUP_ROOT/postgresql/dumps"
LOG_DIR="$BACKUP_ROOT/logs"
LOG_FILE="$LOG_DIR/postgresql-backup.log"
LOCK_DIR="$BACKUP_ROOT/postgresql/.backup.lock"
PGPASSFILE=${FOODSHOP_PGPASSFILE:-"$HOME/Library/Application Support/FoodShop/backup.pgpass"}
PGCONNECT_TIMEOUT=10
unset PGPASSWORD
export PGPASSFILE PGCONNECT_TIMEOUT

DB_HOST=${FOODSHOP_BACKUP_DB_HOST:-127.0.0.1}
DB_PORT=${FOODSHOP_BACKUP_DB_PORT:-5432}
DB_NAME=${FOODSHOP_BACKUP_DB_NAME:-foodshop}
DB_USER=${FOODSHOP_BACKUP_DB_USER:-foodshop_backup}

MODE=backup
FORCE=0
ORCHESTRATED=0
ORCHESTRATED_DUMP=
LOCK_HELD=0
TEMP_DUMP=
TEMP_SHA=

usage() {
  echo "Usage: $0 [--force | --retention-dry-run | --orchestrated-dump ABSOLUTE_PATH]" >&2
  exit 64
}

case $#:${1:-} in
  0:) ;;
  1:--force) FORCE=1 ;;
  1:--retention-dry-run) MODE=retention-dry-run ;;
  2:--orchestrated-dump)
    ORCHESTRATED=1
    ORCHESTRATED_DUMP=$2
    case $ORCHESTRATED_DUMP in
      /*) ;;
      *) usage ;;
    esac
    ;;
  *) usage ;;
esac

timestamp() {
  "$DATE" '+%Y-%m-%dT%H:%M:%S%z'
}

log() {
  level=$1
  shift
  printf '%s %s %s\n' "$(timestamp)" "$level" "$*" >>"$LOG_FILE"
}

prepare_directories() {
  "$MKDIR" -p "$DUMP_DIR" "$LOG_DIR"
  /bin/chmod 0700 "$BACKUP_ROOT" "$BACKUP_ROOT/postgresql" "$DUMP_DIR" "$LOG_DIR"
}

cleanup() {
  status=$?
  if [ -n "$TEMP_DUMP" ] && [ -f "$TEMP_DUMP" ]; then
    "$RM" -f -- "$TEMP_DUMP"
  fi
  if [ -n "$TEMP_SHA" ] && [ -f "$TEMP_SHA" ]; then
    "$RM" -f -- "$TEMP_SHA"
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
    return
  fi

  lock_pid=
  if [ -f "$LOCK_DIR/pid" ]; then
    IFS= read -r lock_pid <"$LOCK_DIR/pid" || lock_pid=
  fi
  case $lock_pid in
    ''|*[!0-9]*)
      log FAILURE "lock exists without a valid PID; manual inspection required"
      ;;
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

strict_dump_name() {
  printf '%s\n' "$1" | /usr/bin/grep -Eq '^foodshop-[0-9]{8}-[0-9]{6}\.dump$'
}

sha_passes() {
  dump=$1
  base=${dump##*/}
  manifest="$dump.sha256"
  [ -f "$manifest" ] || return 1
  recorded=$(/bin/cat "$manifest")
  computed=$("$SHASUM" -a 256 "$dump" | /usr/bin/awk '{print $1}')
  [ "$recorded" = "$computed  $base" ]
}

restore_list_passes() {
  "$PG_RESTORE" --list "$1" >/dev/null 2>&1
}

valid_backup() {
  dump=$1
  [ -f "$dump" ] && [ -s "$dump" ] && sha_passes "$dump" && restore_list_passes "$dump"
}

latest_valid_for_today() {
  today=$1
  found=
  for dump in "$DUMP_DIR"/foodshop-"$today"-[0-9][0-9][0-9][0-9][0-9][0-9].dump; do
    [ -f "$dump" ] || continue
    if valid_backup "$dump"; then
      found=$dump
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
  work=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-retention.XXXXXX")
  candidates="$work/candidates"
  : >"$candidates"

  for dump in "$DUMP_DIR"/foodshop-*.dump; do
    [ -f "$dump" ] || continue
    base=${dump##*/}
    strict_dump_name "$base" || continue
    [ -f "$dump.sha256" ] || continue
    valid_backup "$dump" || continue
    printf '%s\n' "$dump" >>"$candidates"
  done

  /usr/bin/sort -r "$candidates" -o "$candidates"
  while IFS= read -r dump; do
    [ -n "$dump" ] || continue
    base=${dump##*/}
    stamp=${base#foodshop-}
    stamp=${stamp%.dump}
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
      "$RM" -f -- "$dump" "$dump.sha256"
      log RETENTION "deleted dump=$base"
    fi
  done <"$candidates"

  "$RM" -rf -- "$work"
}

prepare_directories

if [ "$MODE" = retention-dry-run ]; then
  perform_retention 1
  exit 0
fi

[ "$ORCHESTRATED" -eq 1 ] || acquire_lock

if [ ! -x "$PG_DUMP" ] || [ ! -x "$PG_RESTORE" ]; then
  log FAILURE "PostgreSQL 17 tools unavailable"
  exit 69
fi
if [ ! -r "$PGPASSFILE" ]; then
  log FAILURE "PGPASSFILE missing or unreadable"
  exit 78
fi
if [ "$("$STAT" -f '%Lp' "$PGPASSFILE")" != 600 ]; then
  log FAILURE "PGPASSFILE permissions must be 0600"
  exit 78
fi

today=$("$DATE" '+%Y%m%d')
if [ "$ORCHESTRATED" -eq 0 ] && [ "$FORCE" -eq 0 ]; then
  if existing=$(latest_valid_for_today "$today"); then
    log SKIP "valid backup already exists dump=${existing##*/}"
    printf 'SKIP %s\n' "$existing"
    exit 0
  fi
fi

if [ "$ORCHESTRATED" -eq 1 ]; then
  final_dump=$ORCHESTRATED_DUMP
  name=${final_dump##*/}
  final_parent=${final_dump%/*}
  [ "$final_parent" != "$final_dump" ] && [ -d "$final_parent" ] || {
    log FAILURE "orchestrated dump parent is missing"
    exit 73
  }
else
  stamp=$("$DATE" '+%Y%m%d-%H%M%S')
  name="foodshop-$stamp.dump"
  final_dump="$DUMP_DIR/$name"
fi
final_sha="$final_dump.sha256"
TEMP_DUMP="$final_dump.tmp"
TEMP_SHA="$final_sha.tmp"

if [ -e "$final_dump" ] || [ -e "$final_sha" ] || [ -e "$TEMP_DUMP" ] || [ -e "$TEMP_SHA" ]; then
  log FAILURE "backup name collision dump=$name"
  exit 73
fi

log START "dump=$name"
if ! "$PG_DUMP" \
  -Fc \
  --compress="${FOODSHOP_PG_COMPRESSION:-gzip:3}" \
  --no-owner \
  --no-privileges \
  --no-password \
  --host="$DB_HOST" \
  --port="$DB_PORT" \
  --username="$DB_USER" \
  --dbname="$DB_NAME" \
  --file="$TEMP_DUMP"; then
  log FAILURE "pg_dump failed dump=$name"
  exit 1
fi

if [ ! -s "$TEMP_DUMP" ]; then
  log FAILURE "empty dump dump=$name"
  exit 1
fi
if ! "$PG_RESTORE" --list "$TEMP_DUMP" >/dev/null 2>&1; then
  log FAILURE "pg_restore validation failed dump=$name"
  exit 1
fi

hash=$("$SHASUM" -a 256 "$TEMP_DUMP" | /usr/bin/awk '{print $1}')
if ! printf '%s\n' "$hash" | /usr/bin/grep -Eq '^[0-9a-f]{64}$'; then
  log FAILURE "SHA-256 generation failed dump=$name"
  exit 1
fi
printf '%s  %s\n' "$hash" "$name" >"$TEMP_SHA"

/bin/chmod 0600 "$TEMP_DUMP" "$TEMP_SHA"
"$MV" "$TEMP_DUMP" "$final_dump"
TEMP_DUMP=
"$MV" "$TEMP_SHA" "$final_sha"
TEMP_SHA=

if ! valid_backup "$final_dump"; then
  log FAILURE "published backup validation failed dump=$name"
  exit 1
fi

size=$("$STAT" -f '%z' "$final_dump")
log SUCCESS "dump=$name size_bytes=$size validation=PASS sha256=PASS"
printf 'SUCCESS %s %s bytes\n' "$final_dump" "$size"

[ "$ORCHESTRATED" -eq 1 ] || perform_retention 0
