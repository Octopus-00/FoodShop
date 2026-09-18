#!/bin/sh

set -eu
umask 077

PATH=/usr/bin:/bin:/usr/sbin:/sbin
TZ=Europe/Zurich
export PATH TZ

DATE=/bin/date
STAT=/usr/bin/stat
SHASUM=/usr/bin/shasum
JQ=/usr/bin/jq
PYTHON3=/usr/bin/python3
PG_RESTORE=${FOODSHOP_PG_RESTORE:-/Applications/Postgres.app/Contents/Versions/17/bin/pg_restore}

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
STORAGE_BACKUP=${FOODSHOP_STORAGE_BACKUP_SCRIPT:-"$SCRIPT_DIR/backup-storage.sh"}
LEGACY_CHECK=${FOODSHOP_LEGACY_CHECK_SCRIPT:-"$SCRIPT_DIR/check-postgres-backup.sh"}
BACKUP_ROOT=${FOODSHOP_BACKUP_ROOT:-"$HOME/Library/Application Support/FoodShop/backups"}
SETS_DIR="$BACKUP_ROOT/sets"
RESTORE_STATE_DIR="$BACKUP_ROOT/restore-tests"
CANDIDATES=

cleanup() {
  status=$?
  [ -z "$CANDIDATES" ] || /bin/rm -f -- "$CANDIDATES"
  exit "$status"
}

trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

strict_set_name() {
  printf '%s\n' "$1" | /usr/bin/grep -Eq '^foodshop-[0-9]{8}-[0-9]{6}$'
}

required_layout_passes() {
  "$PYTHON3" - "$1" <<'PY'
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

sha_passes() {
  artifact=$1
  sha_file=$2
  expected_name=$3
  recorded=$(/bin/cat "$sha_file")
  computed=$("$SHASUM" -a 256 "$artifact" | /usr/bin/awk '{print $1}')
  [ "$recorded" = "$computed  $expected_name" ]
}

metadata_passes() {
  set_dir=$1
  set_name=${set_dir##*/}
  metadata="$set_dir/metadata.json"
  "$JQ" -e --arg set_id "$set_name" '
    .format_version == 1 and .set_id == $set_id and .source_stable == true and
    .database.artifact == "database.dump" and .storage.artifact == "storage.tar" and
    .manifest.artifact == "storage.manifest.tsv" and
    .validation.database_sha256 == "PASS" and .validation.pg_restore_list == "PASS" and
    .validation.storage_sha256 == "PASS" and .validation.storage_archive == "PASS" and
    .validation.storage_manifest == "PASS" and .validation.metadata_json == "PASS"
  ' "$metadata" >/dev/null 2>&1 || return 1

  database_size=$("$STAT" -f '%z' "$set_dir/database.dump")
  storage_size=$("$STAT" -f '%z' "$set_dir/storage.tar")
  database_sha=$("$SHASUM" -a 256 "$set_dir/database.dump" | /usr/bin/awk '{print $1}')
  storage_sha=$("$SHASUM" -a 256 "$set_dir/storage.tar" | /usr/bin/awk '{print $1}')
  manifest_sha=$("$SHASUM" -a 256 "$set_dir/storage.manifest.tsv" | /usr/bin/awk '{print $1}')
  file_count=$(/usr/bin/awk 'END {print NR + 0}' "$set_dir/storage.manifest.tsv")
  source_bytes=$(/usr/bin/awk -F '\t' '{sum += $2} END {print sum + 0}' "$set_dir/storage.manifest.tsv")

  [ "$("$JQ" -r '.database.size_bytes' "$metadata")" = "$database_size" ] &&
    [ "$("$JQ" -r '.database.sha256' "$metadata")" = "$database_sha" ] &&
    [ "$("$JQ" -r '.storage.size_bytes' "$metadata")" = "$storage_size" ] &&
    [ "$("$JQ" -r '.storage.sha256' "$metadata")" = "$storage_sha" ] &&
    [ "$("$JQ" -r '.manifest.sha256' "$metadata")" = "$manifest_sha" ] &&
    [ "$("$JQ" -r '.storage_file_count' "$metadata")" = "$file_count" ] &&
    [ "$("$JQ" -r '.storage_source_bytes' "$metadata")" = "$source_bytes" ] &&
    [ "$("$JQ" -r '.before_manifest_sha256' "$metadata")" = "$manifest_sha" ] &&
    [ "$("$JQ" -r '.after_manifest_sha256' "$metadata")" = "$manifest_sha" ]
}

valid_set() {
  set_dir=$1
  [ -f "$set_dir/COMPLETE" ] || return 1
  required_layout_passes "$set_dir" || return 1
  sha_passes "$set_dir/database.dump" "$set_dir/database.dump.sha256" database.dump || return 1
  "$PG_RESTORE" --list "$set_dir/database.dump" >/dev/null 2>&1 || return 1
  "$STORAGE_BACKUP" validate "$set_dir/storage.tar" "$set_dir/storage.manifest.tsv" "$set_dir/storage.tar.sha256" >/dev/null 2>&1 || return 1
  metadata_passes "$set_dir"
}

latest_valid=
invalid_count=0
candidate_count=0
if [ -d "$SETS_DIR" ]; then
  CANDIDATES=$(/usr/bin/mktemp "${TMPDIR:-/tmp}/foodshop-complete-status.XXXXXX")
  : >"$CANDIDATES"
  for set_dir in "$SETS_DIR"/foodshop-*; do
    [ -d "$set_dir" ] || continue
    strict_set_name "${set_dir##*/}" || continue
    candidate_count=$((candidate_count + 1))
    printf '%s\n' "$set_dir" >>"$CANDIDATES"
  done
  /usr/bin/sort -r "$CANDIDATES" -o "$CANDIDATES"
  while IFS= read -r set_dir; do
    [ -n "$set_dir" ] || continue
    if valid_set "$set_dir"; then
      [ -n "$latest_valid" ] || latest_valid=$set_dir
    else
      invalid_count=$((invalid_count + 1))
    fi
  done <"$CANDIDATES"
fi

if [ -z "$latest_valid" ]; then
  if [ "$candidate_count" -gt 0 ]; then
    echo "status=CRITICAL"
    echo "backup_type=COMPLETE_SET"
    echo "last_backup=NONE"
    echo "invalid_candidates=$invalid_count"
    exit 2
  fi
  set +e
  legacy_output=$("$LEGACY_CHECK" 2>&1)
  legacy_status=$?
  set -e
  echo "backup_type=LEGACY_DB_ONLY"
  printf '%s\n' "$legacy_output"
  exit "$legacy_status"
fi

base=${latest_valid##*/}
stamp=${base#foodshop-}
backup_epoch=$("$DATE" -j -f '%Y%m%d-%H%M%S' "$stamp" '+%s')
now_epoch=$("$DATE" '+%s')
age_seconds=$((now_epoch - backup_epoch))
[ "$age_seconds" -ge 0 ] || age_seconds=0
age_hours=$((age_seconds / 3600))

status=HEALTHY
exit_code=0
if [ "$invalid_count" -gt 0 ] || [ "$age_seconds" -gt 129600 ]; then
  status=CRITICAL
  exit_code=2
elif [ "$age_seconds" -gt 86400 ]; then
  status=WARNING
  exit_code=1
fi

restore_status=NOT_CONFIGURED
restore_set=NONE
restore_timestamp=NONE
restore_duration_seconds=NONE
if [ -d "$RESTORE_STATE_DIR" ]; then
  latest_restore="$RESTORE_STATE_DIR/latest.json"
  latest_success="$RESTORE_STATE_DIR/latest-success.json"
  if [ ! -f "$latest_restore" ] || ! "$JQ" -e '
      .format_version == 1 and (.result == "PASS" or .result == "FAIL") and
      (.completed_epoch | type == "number") and (.duration_seconds | type == "number")
    ' "$latest_restore" >/dev/null 2>&1; then
    restore_status=CRITICAL
  else
    restore_result=$("$JQ" -r '.result' "$latest_restore")
    restore_set=$("$JQ" -r '.set_id // "NONE"' "$latest_restore")
    restore_timestamp=$("$JQ" -r '.completed_at_utc // "NONE"' "$latest_restore")
    restore_duration_seconds=$("$JQ" -r '.duration_seconds' "$latest_restore")
    if [ "$restore_result" = FAIL ]; then
      restore_status=CRITICAL
    elif [ ! -f "$latest_success" ] || ! "$JQ" -e '
        .format_version == 1 and .result == "PASS" and (.completed_epoch | type == "number")
      ' "$latest_success" >/dev/null 2>&1; then
      restore_status=CRITICAL
    else
      success_epoch=$("$JQ" -r '.completed_epoch' "$latest_success")
      restore_age_seconds=$((now_epoch - success_epoch))
      [ "$restore_age_seconds" -ge 0 ] || restore_age_seconds=0
      if [ "$restore_age_seconds" -gt 3024000 ]; then
        restore_status=CRITICAL
      elif [ "$restore_age_seconds" -gt 2678400 ]; then
        restore_status=WARNING
      else
        restore_status=HEALTHY
      fi
    fi
  fi
fi

if [ "$restore_status" = CRITICAL ]; then
  status=CRITICAL
  exit_code=2
elif [ "$restore_status" = WARNING ] && [ "$exit_code" -lt 1 ]; then
  status=WARNING
  exit_code=1
fi

echo "status=$status"
echo "backup_type=COMPLETE_SET"
echo "last_backup=$latest_valid"
echo "set_id=$base"
echo "timestamp=$stamp"
echo "age_hours=$age_hours"
echo "database_sha256=PASS"
echo "pg_restore_list=PASS"
echo "storage_sha256=PASS"
echo "storage_archive=PASS"
echo "storage_manifest=PASS"
echo "coupled_set=PASS"
echo "invalid_candidates=$invalid_count"
echo "last_restore_test=$restore_status"
echo "last_restore_set=$restore_set"
echo "last_restore_timestamp=$restore_timestamp"
echo "last_restore_duration_seconds=$restore_duration_seconds"
exit "$exit_code"
