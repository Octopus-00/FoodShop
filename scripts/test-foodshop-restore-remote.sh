#!/bin/bash
set -Eeuo pipefail
umask 077

[[ -n ${RESTIC_REPOSITORY:-} ]] || { echo "RESTIC_REPOSITORY is required" >&2; exit 78; }
snapshot_id=${1:?usage: test-foodshop-restore-remote.sh SNAPSHOT_ID|latest}
script_dir=$(cd -- "$(dirname -- "$0")" && pwd -P)
restore_script=${FOODSHOP_RESTORE_SCRIPT:-$script_dir/test-foodshop-restore.sh}
work=$(mktemp -d "${TMPDIR:-/tmp}/foodshop-remote-restore.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
restic_cmd=${FOODSHOP_RESTIC:-restic}
flock_cmd=${FOODSHOP_FLOCK:-flock}
lock_file=${FOODSHOP_OPERATIONS_LOCK:-/run/lock/foodshop/operations.lock}
[[ -f $lock_file && ! -L $lock_file ]] || { echo "operations lock is not safely provisioned" >&2; exit 75; }
exec 9>>"$lock_file"
"$flock_cmd" -w "${FOODSHOP_LOCK_TIMEOUT_SECONDS:-0}" 9 || { echo "operations lock is busy" >&2; exit 75; }
if [[ $snapshot_id == latest ]]; then
  snapshot_id=$("$restic_cmd" snapshots --json --latest 1 --tag foodshop | python3 -c \
    'import json,sys; x=json.load(sys.stdin); print(x[0]["id"] if len(x)==1 else "")')
fi
[[ $snapshot_id =~ ^[0-9a-f]{8,64}$ ]] || { echo "invalid or missing snapshot ID" >&2; exit 64; }
"$restic_cmd" restore "$snapshot_id" --target "$work/restored"
set_dir=$(python3 - "$work/restored" <<'PY'
import os
import pathlib
import sys

markers = []
for directory, _, files in os.walk(sys.argv[1]):
    if "COMPLETE" in files:
        markers.append(pathlib.Path(directory))
if len(markers) != 1:
    raise SystemExit("remote snapshot must contain exactly one complete FoodShop set")
print(markers[0])
PY
)
backup_id=$(basename -- "$set_dir")
mkdir -p "$work/backup-root/sets"
mv -- "$set_dir" "$work/backup-root/sets/$backup_id"
FOODSHOP_BACKUP_ROOT="$work/backup-root" \
FOODSHOP_RESTORE_SOURCE=remote FOODSHOP_RESTIC_SNAPSHOT_ID="$snapshot_id" \
FOODSHOP_SHASUM="${FOODSHOP_SHASUM:-$script_dir/lib/shasum-portable.py}" \
FOODSHOP_STAT="${FOODSHOP_STAT:-$script_dir/lib/stat-portable.py}" \
FOODSHOP_BSDTAR="${FOODSHOP_BSDTAR:-bsdtar}" \
  "$restore_script" --force --set "$backup_id"
