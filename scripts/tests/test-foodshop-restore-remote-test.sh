#!/bin/bash
set -Eeuo pipefail
work=$(mktemp -d "${TMPDIR:-/tmp}/foodshop-remote-wrapper-test.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/bin"
: >"$work/operations.lock"
cat >"$work/bin/restic" <<'SH'
#!/bin/bash
if [[ $1 == snapshots ]]; then
  if [[ ${FOODSHOP_TEST_SNAPSHOT_AMBIGUOUS:-0} == 1 ]]; then
    echo '[{"id":"abcdef1234567890"},{"id":"fedcba0987654321"}]'
  else
    echo '[{"id":"abcdef1234567890"}]'
  fi
  exit 0
fi
[[ $1 == restore && $3 == --target ]]
dir="$4/remote/path/foodshop-20260929T120000Z-0123456789abcdef"
mkdir -p "$dir"; : >"$dir/COMPLETE"
if [[ ${FOODSHOP_TEST_SET_AMBIGUOUS:-0} == 1 ]]; then
  other="$4/other/foodshop-20260929T120001Z-fedcba0987654321"
  mkdir -p "$other"; : >"$other/COMPLETE"
fi
SH
cat >"$work/bin/restore" <<'SH'
#!/bin/bash
[[ $1 == --force && $2 == --set && $3 == foodshop-20260929T120000Z-0123456789abcdef ]]
[[ $FOODSHOP_RESTORE_SOURCE == remote && $FOODSHOP_RESTIC_SNAPSHOT_ID == abcdef1234567890 ]]
[[ -f "$FOODSHOP_BACKUP_ROOT/sets/$3/COMPLETE" ]]
echo PASS
SH
cat >"$work/bin/flock" <<'SH'
#!/bin/sh
exit 0
SH
chmod 0700 "$work/bin/"*
RESTIC_REPOSITORY=test RESTIC_PASSWORD_FILE="$work/password" \
FOODSHOP_RESTIC="$work/bin/restic" FOODSHOP_RESTORE_SCRIPT="$work/bin/restore" \
FOODSHOP_FLOCK="$work/bin/flock" FOODSHOP_OPERATIONS_LOCK="$work/operations.lock" \
  "$(cd -- "$(dirname -- "$0")/.." && pwd -P)/test-foodshop-restore-remote.sh" abcdef1234567890 >/dev/null
RESTIC_REPOSITORY=test RESTIC_PASSWORD_FILE="$work/password" \
FOODSHOP_RESTIC="$work/bin/restic" FOODSHOP_RESTORE_SCRIPT="$work/bin/restore" \
FOODSHOP_FLOCK="$work/bin/flock" FOODSHOP_OPERATIONS_LOCK="$work/operations.lock" \
  "$(cd -- "$(dirname -- "$0")/.." && pwd -P)/test-foodshop-restore-remote.sh" latest >/dev/null
if RESTIC_REPOSITORY=test RESTIC_PASSWORD_FILE="$work/password" \
FOODSHOP_RESTIC="$work/bin/restic" FOODSHOP_RESTORE_SCRIPT="$work/bin/restore" \
FOODSHOP_FLOCK="$work/bin/flock" FOODSHOP_OPERATIONS_LOCK="$work/operations.lock" \
FOODSHOP_TEST_SNAPSHOT_AMBIGUOUS=1 \
  "$(cd -- "$(dirname -- "$0")/.." && pwd -P)/test-foodshop-restore-remote.sh" latest >/dev/null 2>&1; then
  exit 1
fi
if RESTIC_REPOSITORY=test RESTIC_PASSWORD_FILE="$work/password" \
FOODSHOP_RESTIC="$work/bin/restic" FOODSHOP_RESTORE_SCRIPT="$work/bin/restore" \
FOODSHOP_FLOCK="$work/bin/flock" FOODSHOP_OPERATIONS_LOCK="$work/operations.lock" \
FOODSHOP_TEST_SET_AMBIGUOUS=1 \
  "$(cd -- "$(dirname -- "$0")/.." && pwd -P)/test-foodshop-restore-remote.sh" abcdef1234567890 >/dev/null 2>&1; then
  exit 1
fi
echo 'PASS test-foodshop-restore-remote-test'
