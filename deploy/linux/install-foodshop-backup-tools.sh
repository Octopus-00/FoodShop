#!/usr/bin/env bash
set -Eeuo pipefail

[[ ${EUID} -eq 0 ]] || { echo 'install-foodshop-backup-tools: root required' >&2; exit 1; }
repo_root=$(cd -- "$(dirname -- "$0")/../.." && pwd -P)
destination=/usr/local/libexec/foodshop-backup
install -d -o root -g foodshop-backup -m 0550 "$destination" "$destination/lib"
for name in backup-foodshop-linux.sh backup-foodshop.sh backup-postgres.sh backup-storage.sh \
  test-foodshop-restore.sh test-foodshop-restore-remote.sh; do
  install -o root -g foodshop-backup -m 0550 "$repo_root/scripts/$name" "$destination/$name"
done
for name in shasum-portable.py stat-portable.py; do
  install -o root -g foodshop-backup -m 0550 "$repo_root/scripts/lib/$name" "$destination/lib/$name"
done
echo 'install-foodshop-backup-tools: installed versioned tools without secrets or service activation'
