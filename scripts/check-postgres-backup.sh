#!/bin/sh

set -eu
umask 077

PATH=/usr/bin:/bin:/usr/sbin:/sbin
TZ=Europe/Zurich
export PATH TZ

PG_RESTORE=/Applications/Postgres.app/Contents/Versions/17/bin/pg_restore
SHASUM=/usr/bin/shasum
DATE=/bin/date
STAT=/usr/bin/stat

BACKUP_ROOT=${FOODSHOP_BACKUP_ROOT:-"$HOME/Library/Application Support/FoodShop/backups"}
DUMP_DIR="$BACKUP_ROOT/postgresql/dumps"
CANDIDATES=

cleanup() {
  status=$?
  if [ -n "$CANDIDATES" ] && [ -f "$CANDIDATES" ]; then
    /bin/rm -f -- "$CANDIDATES"
  fi
  exit "$status"
}

trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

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

latest_valid=
invalid_count=0

if [ -d "$DUMP_DIR" ]; then
  CANDIDATES=$(/usr/bin/mktemp "${TMPDIR:-/tmp}/foodshop-status.XXXXXX")
  : >"$CANDIDATES"
  for dump in "$DUMP_DIR"/foodshop-*.dump; do
    [ -f "$dump" ] || continue
    base=${dump##*/}
    strict_dump_name "$base" || continue
    printf '%s\n' "$dump" >>"$CANDIDATES"
  done
  /usr/bin/sort -r "$CANDIDATES" -o "$CANDIDATES"

  while IFS= read -r dump; do
    [ -n "$dump" ] || continue
    if [ -s "$dump" ] && sha_passes "$dump" && restore_list_passes "$dump"; then
      [ -n "$latest_valid" ] || latest_valid=$dump
    else
      invalid_count=$((invalid_count + 1))
    fi
  done <"$CANDIDATES"
fi

if [ -z "$latest_valid" ]; then
  echo "status=CRITICAL"
  echo "last_backup=NONE"
  echo "sha256=FAIL"
  echo "pg_restore_list=FAIL"
  echo "last_restore_test=NOT_CONFIGURED"
  exit 2
fi

base=${latest_valid##*/}
stamp=${base#foodshop-}
stamp=${stamp%.dump}
backup_epoch=$("$DATE" -j -f '%Y%m%d-%H%M%S' "$stamp" '+%s')
now_epoch=$("$DATE" '+%s')
age_seconds=$((now_epoch - backup_epoch))
[ "$age_seconds" -ge 0 ] || age_seconds=0
age_hours=$((age_seconds / 3600))
size=$("$STAT" -f '%z' "$latest_valid")

status=HEALTHY
exit_code=0
if [ "$invalid_count" -gt 0 ] || [ "$age_seconds" -gt 129600 ]; then
  status=CRITICAL
  exit_code=2
elif [ "$age_seconds" -gt 86400 ]; then
  status=WARNING
  exit_code=1
fi

echo "status=$status"
echo "last_backup=$latest_valid"
echo "timestamp=$stamp"
echo "age_hours=$age_hours"
echo "size_bytes=$size"
echo "sha256=PASS"
echo "pg_restore_list=PASS"
echo "invalid_candidates=$invalid_count"
echo "last_restore_test=NOT_CONFIGURED"
exit "$exit_code"
