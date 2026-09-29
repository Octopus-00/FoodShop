#!/usr/bin/env bash
set -Eeuo pipefail

readonly backup_user=foodshop-backup
readonly backup_group=foodshop-backup

fail() { printf 'provision-foodshop-backup: %s\n' "$1" >&2; exit 1; }
[[ ${EUID} -eq 0 ]] || fail "root privileges are required"
command -v setfacl >/dev/null || fail "setfacl is required (Debian package: acl)"
command -v systemd-tmpfiles >/dev/null || fail "systemd-tmpfiles is required"

getent group "$backup_group" >/dev/null || groupadd --system "$backup_group"
if getent passwd "$backup_user" >/dev/null; then
  [[ $(getent passwd "$backup_user" | cut -d: -f7) == /usr/sbin/nologin ]] || fail "existing backup user has an unexpected shell"
else
  useradd --system --gid "$backup_group" --home-dir /var/lib/foodshop-backup \
    --create-home --shell /usr/sbin/nologin --comment "FoodShop backup" "$backup_user"
fi

install -d -o "$backup_user" -g "$backup_group" -m 0700 /var/lib/foodshop-backup
install -d -o "$backup_user" -g "$backup_group" -m 0700 /var/backups/foodshop
install -d -o root -g "$backup_group" -m 0750 /etc/foodshop-backup
install -d -o root -g "$backup_group" -m 0750 /run/lock/foodshop

# /run is volatile. tmpfiles recreates the shared inode at boot with a mode
# that lets both the root coordinator and the unprivileged restore test lock it,
# while the non-writable parent prevents replacement of a lock currently held.
cat >/etc/tmpfiles.d/foodshop-backup.conf <<'EOF'
d /run/lock/foodshop 0750 root foodshop-backup -
f /run/lock/foodshop/operations.lock 0660 root foodshop-backup -
EOF
chmod 0644 /etc/tmpfiles.d/foodshop-backup.conf
systemd-tmpfiles --create /etc/tmpfiles.d/foodshop-backup.conf
[[ -f /run/lock/foodshop/operations.lock && ! -L /run/lock/foodshop/operations.lock ]] || fail "operations lock was not safely provisioned"
chown root:"$backup_group" /run/lock/foodshop/operations.lock
chmod 0660 /run/lock/foodshop/operations.lock

[[ -d /var/lib/foodshop/storage ]] || fail "/var/lib/foodshop/storage must be provisioned first"
setfacl -R -m "u:${backup_user}:rX" /var/lib/foodshop/storage
setfacl -m "d:u:${backup_user}:rX" /var/lib/foodshop/storage

if [[ -e /etc/foodshop-backup/backup.env ]]; then
  chown root:"$backup_group" /etc/foodshop-backup/backup.env
  chmod 0640 /etc/foodshop-backup/backup.env
fi

for secret in backup.pgpass restore-test.pgpass restic-password; do
  path="/etc/foodshop-backup/$secret"
  if [[ -e $path ]]; then
    chown "$backup_user:$backup_group" "$path"
    chmod 0600 "$path"
  fi
done
printf '%s\n' "provision-foodshop-backup: filesystem and identity ready; no secret, repository, provider or timer was configured"
