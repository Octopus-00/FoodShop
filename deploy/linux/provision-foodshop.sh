#!/usr/bin/env bash
set -Eeuo pipefail

readonly runtime_user="foodshop"
readonly runtime_group="foodshop"
readonly runtime_home="/var/lib/foodshop"
readonly runtime_shell="/usr/sbin/nologin"

fail() {
  printf 'provision-foodshop: %s\n' "$1" >&2
  exit 1
}

[[ ${EUID} -eq 0 ]] || fail "root privileges are required"

if ! getent group "${runtime_group}" >/dev/null; then
  groupadd --system "${runtime_group}"
fi

if getent passwd "${runtime_user}" >/dev/null; then
  passwd_entry="$(getent passwd "${runtime_user}")"
  [[ "$(cut -d: -f6 <<<"${passwd_entry}")" == "${runtime_home}" ]] || fail "existing foodshop user has an unexpected home"
  [[ "$(cut -d: -f7 <<<"${passwd_entry}")" == "${runtime_shell}" ]] || fail "existing foodshop user has an unexpected shell"
  [[ "$(id -gn "${runtime_user}")" == "${runtime_group}" ]] || fail "existing foodshop user has an unexpected primary group"
  [[ "$(id -Gn "${runtime_user}")" == "${runtime_group}" ]] || fail "existing foodshop user has unexpected supplementary groups"
else
  useradd --system --gid "${runtime_group}" --home-dir "${runtime_home}" \
    --no-create-home --shell "${runtime_shell}" --comment "FoodShop runtime" "${runtime_user}"
fi

install -d -o root -g "${runtime_group}" -m 0750 /opt/foodshop
install -d -o root -g "${runtime_group}" -m 0550 /opt/foodshop/releases
install -d -o root -g root -m 0750 /srv/foodshop /srv/foodshop/client /srv/foodshop/client/releases
install -d -o "${runtime_user}" -g "${runtime_group}" -m 0750 "${runtime_home}" "${runtime_home}/storage"
install -d -o root -g "${runtime_group}" -m 0750 /etc/foodshop
install -d -o root -g root -m 0700 /var/backups/foodshop

if [[ -e /etc/foodshop/foodshop.env ]]; then
  chown root:"${runtime_group}" /etc/foodshop/foodshop.env
  chmod 0640 /etc/foodshop/foodshop.env
fi

if getent group caddy >/dev/null; then
  chown root:caddy /srv/foodshop /srv/foodshop/client /srv/foodshop/client/releases
  chmod 0750 /srv/foodshop /srv/foodshop/client /srv/foodshop/client/releases
else
  printf '%s\n' "provision-foodshop: caddy group absent; frontend ownership remains root:root until Caddy installation" >&2
fi

printf '%s\n' "provision-foodshop: filesystem foundation ready; no release, secret, symlink, service, firewall or SSH setting was installed"
