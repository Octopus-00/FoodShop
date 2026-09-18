#!/bin/sh

set -eu
umask 077

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
SCRIPTS_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && /bin/pwd -P)
MONITOR="$SCRIPTS_DIR/monitor-foodshop-backups.sh"
WORK=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-monitor-test.XXXXXX")
TOOLS="$WORK/tools"
CHECK_JSON="$WORK/check.json"
CHECK_EXIT="$WORK/check.exit"
NOTIFICATIONS="$WORK/notifications.jsonl"
NOTIFIER_EXIT="$WORK/notifier.exit"
/bin/mkdir -p "$TOOLS"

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

cat >"$TOOLS/check" <<'SH'
#!/bin/sh
[ -z "${FAKE_CHECK_SLEEP_SECONDS:-}" ] || /bin/sleep "$FAKE_CHECK_SLEEP_SECONDS"
/bin/cat "${FAKE_CHECK_JSON:?}"
exit "$(/bin/cat "${FAKE_CHECK_EXIT:?}")"
SH

cat >"$TOOLS/launchctl" <<'SH'
#!/bin/sh
[ "$1" = print ] || exit 64
case $2 in
  */com.foodshop.postgres-backup) file=${FAKE_BACKUP_JOB:?} ;;
  */com.foodshop.restore-test) file=${FAKE_RESTORE_JOB:?} ;;
  *) exit 113 ;;
esac
[ -f "$file" ] || exit 113
/bin/cat "$file"
SH

cat >"$TOOLS/osascript" <<'PY'
#!/usr/bin/python3
import json, os, pathlib, sys
entry = {"argv": sys.argv[1:], "stdin": sys.stdin.read()}
with pathlib.Path(os.environ["FAKE_NOTIFICATIONS"]).open("a", encoding="utf-8") as stream:
    stream.write(json.dumps(entry, ensure_ascii=False) + "\n")
raise SystemExit(int(pathlib.Path(os.environ["FAKE_NOTIFIER_EXIT"]).read_text().strip()))
PY
/bin/chmod 0700 "$TOOLS"/*

BACKUP_JOB="$WORK/backup-job.txt"
RESTORE_JOB="$WORK/restore-job.txt"
cat >"$BACKUP_JOB" <<'EOF'
gui/501/com.foodshop.postgres-backup = {
  state = not running
  runs = 9
  last exit code = 0
}
EOF
cat >"$RESTORE_JOB" <<'EOF'
gui/501/com.foodshop.restore-test = {
  last exit code = 0
  state = not running
  runs = 3
}
EOF
printf '0\n' >"$NOTIFIER_EXIT"
: >"$NOTIFICATIONS"

write_check() {
  status=$1
  exit_code=$2
  reasons=$3
  /usr/bin/jq -n --arg status "$status" --argjson exit_code "$exit_code" --argjson reasons "$reasons" '
    {
      format_version: 1,
      status: $status,
      exit_code: $exit_code,
      backup: {type:"COMPLETE_SET",set_id:"foodshop-20260918-163623",timestamp:"20260918-163623",age_hours:1,invalid_candidates:0,validation:{}},
      restore: {status:"HEALTHY",set_id:"foodshop-20260918-163623",timestamp:"2026-09-18T15:49:20Z",duration_seconds:4,run_id:"foodshop-restore-20260918-174916-96398",error_code:null},
      reasons: $reasons
    }
  ' >"$CHECK_JSON"
  printf '%s\n' "$exit_code" >"$CHECK_EXIT"
}

run_monitor() {
  root=$1
  now=$2
  shift 2
  FOODSHOP_TESTING=1 FOODSHOP_BACKUP_ROOT="$root" \
    FOODSHOP_MONITOR_CHECK_SCRIPT="$TOOLS/check" \
    FOODSHOP_MONITOR_LAUNCHCTL="$TOOLS/launchctl" \
    FOODSHOP_MONITOR_OSASCRIPT="$TOOLS/osascript" \
    FOODSHOP_MONITOR_NOW_EPOCH="$now" \
    FAKE_CHECK_JSON="$CHECK_JSON" FAKE_CHECK_EXIT="$CHECK_EXIT" \
    FAKE_BACKUP_JOB="$BACKUP_JOB" FAKE_RESTORE_JOB="$RESTORE_JOB" \
    FAKE_NOTIFICATIONS="$NOTIFICATIONS" FAKE_NOTIFIER_EXIT="$NOTIFIER_EXIT" \
    "$MONITOR" "$@"
}

capture_monitor() {
  expected=$1
  root=$2
  now=$3
  shift 3
  set +e
  CAPTURED_OUTPUT=$(run_monitor "$root" "$now" "$@" 2>&1)
  CAPTURED_STATUS=$?
  set -e
  [ "$CAPTURED_STATUS" -eq "$expected" ] || fail "exit $CAPTURED_STATUS, expected $expected: $CAPTURED_OUTPUT"
}

notification_count() {
  /usr/bin/wc -l <"$NOTIFICATIONS" | /usr/bin/tr -d ' '
}

BASE_NOW=1789747200
ROOT="$WORK/runtime"

# Dry-run against a healthy state has no runtime side effect.
write_check HEALTHY 0 '[]'
capture_monitor 0 "$ROOT" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.decision == "INITIALIZE_SILENT" and .status == "HEALTHY"' >/dev/null || fail "healthy dry-run"
[ ! -e "$ROOT/monitoring" ] && [ ! -e "$ROOT/logs/foodshop-monitor.log" ] || fail "dry-run wrote runtime state"

# Initial healthy run persists silently with private permissions.
capture_monitor 0 "$ROOT" "$BASE_NOW"
[ "$(notification_count)" -eq 0 ] || fail "initial healthy notification"
[ "$(/usr/bin/stat -f '%Lp' "$ROOT/monitoring")" = 700 ] || fail "monitoring directory permissions"
[ "$(/usr/bin/stat -f '%Lp' "$ROOT/monitoring/state.json")" = 600 ] || fail "state permissions"
[ "$(/usr/bin/stat -f '%Lp' "$ROOT/logs/foodshop-monitor.log")" = 600 ] || fail "log permissions"
/usr/bin/jq -e '.format_version == 1 and .current_status == "HEALTHY" and .last_notification_status == "NONE"' "$ROOT/monitoring/state.json" >/dev/null || fail "initial state schema"
[ ! -e "$ROOT/monitoring/.monitor.lock" ] || fail "monitor lock cleanup"
[ -z "$(/usr/bin/find "$ROOT/monitoring" -name '.state.json.tmp.*' -print -quit)" ] || fail "temporary state cleanup"
[ ! -e "$ROOT/logs/foodshop-monitor.log.1" ] || fail "small log rotated"

# Warning transition, deduplication, and changed-warning fingerprint.
write_check WARNING 1 '["backup_stale_warning"]'
capture_monitor 1 "$ROOT" $((BASE_NOW + 60))
[ "$(notification_count)" -eq 1 ] || fail "warning notification"
capture_monitor 1 "$ROOT" $((BASE_NOW + 120))
[ "$(notification_count)" -eq 1 ] || fail "warning duplicate"
write_check WARNING 1 '["restore_stale_warning"]'
capture_monitor 1 "$ROOT" $((BASE_NOW + 180))
[ "$(notification_count)" -eq 2 ] || fail "changed warning was not notified"

# Critical aggregation, deterministic ordering, and 24-hour reminder clock.
write_check CRITICAL 2 '["restore_last_failed","backup_stale_critical"]'
capture_monitor 2 "$ROOT" $((BASE_NOW + 240))
[ "$(notification_count)" -eq 3 ] || fail "critical notification"
fingerprint_one=$(printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -r '.fingerprint')
write_check CRITICAL 2 '["backup_stale_critical","restore_last_failed"]'
capture_monitor 2 "$ROOT" $((BASE_NOW + 300)) --dry-run
fingerprint_two=$(printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -r '.fingerprint')
[ "$fingerprint_one" = "$fingerprint_two" ] || fail "reason order changed fingerprint"
capture_monitor 2 "$ROOT" $((BASE_NOW + 360))
[ "$(notification_count)" -eq 3 ] || fail "early critical reminder"
capture_monitor 2 "$ROOT" $((BASE_NOW + 240 + 86400))
[ "$(notification_count)" -eq 4 ] || fail "24-hour critical reminder"

# A notifier failure keeps last_notified_at and retries immediately.
previous_notified=$(/usr/bin/jq -r '.last_notified_at' "$ROOT/monitoring/state.json")
write_check CRITICAL 2 '["backup_invalid_candidate"]'
printf '70\n' >"$NOTIFIER_EXIT"
capture_monitor 70 "$ROOT" $((BASE_NOW + 87000))
[ "$(/usr/bin/jq -r '.last_notified_at' "$ROOT/monitoring/state.json")" = "$previous_notified" ] || fail "failed notifier advanced reminder clock"
[ "$(/usr/bin/jq -r '.pending_notification' "$ROOT/monitoring/state.json")" = INCIDENT ] || fail "failed notification not pending"
printf '0\n' >"$NOTIFIER_EXIT"
before_retry=$(notification_count)
capture_monitor 2 "$ROOT" $((BASE_NOW + 87060))
[ "$(notification_count)" -eq $((before_retry + 1)) ] || fail "failed notification not retried"

# Recovery is notified and persisted; the healthy fingerprint allows a future recurrence.
write_check HEALTHY 0 '[]'
capture_monitor 0 "$ROOT" $((BASE_NOW + 87120))
/usr/bin/jq -e '.current_status == "HEALTHY" and .last_recovery_at != null and .pending_notification == null' "$ROOT/monitoring/state.json" >/dev/null || fail "recovery state"
recovery_notifications=$(notification_count)
write_check CRITICAL 2 '["backup_invalid_candidate"]'
capture_monitor 2 "$ROOT" $((BASE_NOW + 87180))
[ "$(notification_count)" -eq $((recovery_notifications + 1)) ] || fail "recurrent incident after recovery was not notified"

# Check failures and JSON/exit mismatches are internal CRITICAL errors.
write_check HEALTHY 0 '[]'
printf '70\n' >"$CHECK_EXIT"
capture_monitor 70 "$WORK/internal-exit" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.status == "CRITICAL" and .reasons == ["check_unexpected_exit"]' >/dev/null || fail "unexpected check exit"
write_check HEALTHY 0 '[]'
printf '2\n' >"$CHECK_EXIT"
capture_monitor 70 "$WORK/mismatch" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.reasons == ["check_contract_mismatch"]' >/dev/null || fail "JSON/exit mismatch"

# Scheduler parser is order-independent; missing last exit and missing jobs are critical.
write_check HEALTHY 0 '[]'
cat >"$BACKUP_JOB" <<'EOF'
last exit code = 0
state = not running
path = /synthetic/path
EOF
capture_monitor 0 "$WORK/scheduler-order" "$BASE_NOW" --dry-run
cat >"$BACKUP_JOB" <<'EOF'
state = not running
runs = 1
EOF
capture_monitor 2 "$WORK/scheduler-unreadable" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.reasons | index("backup_scheduler_unreadable")' >/dev/null || fail "missing scheduler exit"
/bin/rm "$BACKUP_JOB"
capture_monitor 2 "$WORK/scheduler-missing" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.reasons | index("backup_scheduler_missing")' >/dev/null || fail "missing scheduler"
cat >"$BACKUP_JOB" <<'EOF'
state = not running
last exit code = 0
EOF

# Scheduler and backup incidents are aggregated into one notification.
cat >"$BACKUP_JOB" <<'EOF'
state = not running
last exit code = 5
EOF
write_check CRITICAL 2 '["backup_stale_critical"]'
AGGREGATE_ROOT="$WORK/aggregate"
aggregate_before=$(notification_count)
capture_monitor 2 "$AGGREGATE_ROOT" "$BASE_NOW"
[ "$(notification_count)" -eq $((aggregate_before + 1)) ] || fail "aggregated incident notification count"
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '
  .reasons == ["backup_scheduler_failed","backup_stale_critical"]
' >/dev/null || fail "scheduler and backup aggregation"
cat >"$BACKUP_JOB" <<'EOF'
state = not running
last exit code = 0
EOF

# Active backup locks defer; stale locks are critical and never mutated.
ACTIVE_ROOT="$WORK/active-lock"
/bin/mkdir -p "$ACTIVE_ROOT/.foodshop-backup.lock"
printf '%s\n' "$$" >"$ACTIVE_ROOT/.foodshop-backup.lock/pid"
capture_monitor 0 "$ACTIVE_ROOT" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.decision == "DEFER_ACTIVE_BACKUP_LOCK"' >/dev/null || fail "active lock handling"
[ -d "$ACTIVE_ROOT/.foodshop-backup.lock" ] || fail "active backup lock mutated"
STALE_ROOT="$WORK/stale-lock"
/bin/mkdir -p "$STALE_ROOT/.foodshop-backup.lock"
printf '99999999\n' >"$STALE_ROOT/.foodshop-backup.lock/pid"
capture_monitor 2 "$STALE_ROOT" "$BASE_NOW" --dry-run
printf '%s\n' "$CAPTURED_OUTPUT" | /usr/bin/jq -e '.reasons | index("backup_lock_stale")' >/dev/null || fail "stale lock handling"
[ -d "$STALE_ROOT/.foodshop-backup.lock" ] || fail "stale backup lock mutated"

# A concurrent monitor keeps its private lock and is rejected without side effects.
MONITOR_LOCK_ROOT="$WORK/monitor-lock"
/bin/mkdir -p "$MONITOR_LOCK_ROOT/monitoring"
/bin/mkdir "$MONITOR_LOCK_ROOT/monitoring/.monitor.lock"
capture_monitor 75 "$MONITOR_LOCK_ROOT" "$BASE_NOW"
[ -d "$MONITOR_LOCK_ROOT/monitoring/.monitor.lock" ] || fail "concurrent monitor lock removed"

# Corrupt or unknown state is not overwritten automatically.
for fixture in corrupt unknown; do
  state_root="$WORK/state-$fixture"
  /bin/mkdir -p "$state_root/monitoring"
  if [ "$fixture" = corrupt ]; then printf '{broken\n' >"$state_root/monitoring/state.json"; else printf '{"format_version":99}\n' >"$state_root/monitoring/state.json"; fi
  before=$(/usr/bin/shasum -a 256 "$state_root/monitoring/state.json" | /usr/bin/awk '{print $1}')
  capture_monitor 70 "$state_root" "$BASE_NOW"
  after=$(/usr/bin/shasum -a 256 "$state_root/monitoring/state.json" | /usr/bin/awk '{print $1}')
  [ "$before" = "$after" ] || fail "$fixture state overwritten"
done

# AppleScript data is passed as argv, including quotes, slashes, pipes, Unicode, and newlines.
TEST_ROOT="$WORK/test-notification"
special_title='FoodShop "été" \\ | 東京'
special_message='ligne 1
ligne "2" \\ | Genève'
before_test=$(notification_count)
FOODSHOP_MONITOR_TEST_TITLE="$special_title" FOODSHOP_MONITOR_TEST_MESSAGE="$special_message" \
  run_monitor "$TEST_ROOT" "$BASE_NOW" --test-notification >/dev/null
[ "$(notification_count)" -eq $((before_test + 1)) ] || fail "test notification not captured"
/usr/bin/tail -n 1 "$NOTIFICATIONS" | /usr/bin/jq -e --arg title "$special_title" --arg message "$special_message" '
  .argv == ["-", $title, $message] and (.stdin | contains("display notification"))
' >/dev/null || fail "AppleScript argv safety"
[ ! -e "$TEST_ROOT/monitoring" ] && [ ! -e "$TEST_ROOT/logs/foodshop-monitor.log" ] || fail "test notification mutated state"

# Sensitive untrusted values are rejected without reaching payload, logs, or state.
SECRET_ROOT="$WORK/secret"
write_check CRITICAL 2 '["password_super_secret"]'
capture_monitor 70 "$SECRET_ROOT" "$BASE_NOW"
if /usr/bin/grep -R -n 'super_secret' "$SECRET_ROOT" "$NOTIFICATIONS" >/dev/null 2>&1; then fail "sensitive check value leaked"; fi

# Log rotation keeps only .1 through .5 and leaves no temporary state or lock.
write_check HEALTHY 0 '[]'
ROTATE_ROOT="$WORK/rotation"
capture_monitor 0 "$ROTATE_ROOT" "$BASE_NOW"
if ! /bin/dd if=/dev/zero of="$ROTATE_ROOT/logs/foodshop-monitor.log" bs=1048576 count=1 2>/dev/null; then fail "unable to prepare rotation fixture"; fi
for generation in 1 2 3 4 5; do printf 'old %s\n' "$generation" >"$ROTATE_ROOT/logs/foodshop-monitor.log.$generation"; done
capture_monitor 0 "$ROTATE_ROOT" $((BASE_NOW + 1))
[ -f "$ROTATE_ROOT/logs/foodshop-monitor.log.1" ] || fail "large log not rotated"
[ ! -e "$ROTATE_ROOT/logs/foodshop-monitor.log.6" ] || fail "too many log generations"
[ ! -e "$ROTATE_ROOT/monitoring/.monitor.lock" ] || fail "rotation monitor lock cleanup"
[ -z "$(/usr/bin/find "$ROTATE_ROOT/monitoring" -name '.state.json.tmp.*' -print -quit)" ] || fail "rotation temp state cleanup"

# Signals clean the monitor lock safely.
SIGNAL_ROOT="$WORK/signal"
FAKE_CHECK_SLEEP_SECONDS=5 FOODSHOP_TESTING=1 FOODSHOP_BACKUP_ROOT="$SIGNAL_ROOT" \
  FOODSHOP_MONITOR_CHECK_SCRIPT="$TOOLS/check" FOODSHOP_MONITOR_LAUNCHCTL="$TOOLS/launchctl" \
  FOODSHOP_MONITOR_OSASCRIPT="$TOOLS/osascript" FOODSHOP_MONITOR_NOW_EPOCH="$BASE_NOW" \
  FAKE_CHECK_JSON="$CHECK_JSON" FAKE_CHECK_EXIT="$CHECK_EXIT" FAKE_BACKUP_JOB="$BACKUP_JOB" \
  FAKE_RESTORE_JOB="$RESTORE_JOB" FAKE_NOTIFICATIONS="$NOTIFICATIONS" FAKE_NOTIFIER_EXIT="$NOTIFIER_EXIT" \
  "$MONITOR" >/dev/null 2>&1 &
monitor_pid=$!
attempt=0
while [ ! -d "$SIGNAL_ROOT/monitoring/.monitor.lock" ] && [ "$attempt" -lt 20 ]; do /bin/sleep 0.1; attempt=$((attempt + 1)); done
[ -d "$SIGNAL_ROOT/monitoring/.monitor.lock" ] || fail "signal test lock missing"
if ! /bin/kill -TERM "$monitor_pid"; then fail "signal test monitor exited before TERM"; fi
set +e
wait "$monitor_pid"
signal_status=$?
set -e
[ "$signal_status" -eq 143 ] || fail "signal exit $signal_status"
[ ! -e "$SIGNAL_ROOT/monitoring/.monitor.lock" ] || fail "signal lock cleanup"

echo "PASS monitor-foodshop-backups-test"
