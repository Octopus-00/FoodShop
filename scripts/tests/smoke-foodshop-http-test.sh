#!/bin/bash
set -Eeuo pipefail

root=$(cd -- "$(dirname -- "$0")/../.." && pwd -P)
script="$root/scripts/smoke-foodshop-http.sh"
config="$root/deploy/nginx/foodshop.conf"

bash -n "$script"

headers=$(mktemp "${TMPDIR:-/tmp}/foodshop-http-headers.XXXXXX")
trap 'rm -f -- "$headers"' EXIT

# Exercise the helper defined by the production smoke script without executing
# the HTTP matrix. These fixtures use CRLF exactly like curl -D output.
eval "$(sed -n '/^header() {/,/^}/p' "$script")"

for captcha_header in \
  X-FoodShop-Captcha-ID \
  X-Foodshop-Captcha-Id \
  x-foodshop-captcha-id \
  X-FOODSHOP-CAPTCHA-ID
do
  printf '%s: opaque-value-123\r\n' "$captcha_header" >"$headers"
  [[ $(header X-FoodShop-Captcha-ID) == opaque-value-123 ]]
done

{
  printf 'HTTP/2 200\r\n'
  printf 'lOcAtIoN: https://zozan-shop.ch/fr/\r\n'
  printf 'CONTENT-TYPE: text/html; charset=utf-8\r\n'
  printf 'cache-control: no-cache, must-revalidate\r\n'
  printf 'X-rObOtS-TaG: noindex, nofollow\r\n'
  printf 'aLlOw: POST\r\n'
} >"$headers"
[[ $(header Location) == https://zozan-shop.ch/fr/ ]]
[[ $(header Content-Type) == 'text/html; charset=utf-8' ]]
[[ $(header Cache-Control) == 'no-cache, must-revalidate' ]]
[[ $(header X-Robots-Tag) == 'noindex, nofollow' ]]
[[ $(header Allow) == POST ]]

grep -Fq 'BASE_URL' "$script"
grep -Fq 'SMOKE_RESOLVE_IP' "$script"
grep -Fq 'method_options=(--head)' "$script"
grep -Fq '/api/contact/captcha' "$script"
grep -Fq '/contact/captcha' "$script"
grep -Fq '/shopfoo' "$script"
grep -Fq '/adminfoo' "$script"
grep -Fq 'max-age=31536000, immutable' "$script"
grep -Fq 'X-Robots-Tag' "$script"
grep -Fq '[[ $captcha_id =~ ^[A-Za-z0-9_-]{43}$ ]]' "$script"
if grep -Fq 'IGNORECASE' "$script"; then
  echo 'non-portable awk IGNORECASE dependency in smoke script' >&2
  exit 1
fi
if grep -Fq '${actual,,}' "$script"; then
  echo 'non-portable Bash lowercase expansion in smoke script' >&2
  exit 1
fi

grep -Fq 'root /srv/foodshop/client/current;' "$config"
grep -Fq 'error_page 404 =404 /__foodshop_404;' "$config"
grep -Fq 'proxy_pass http://127.0.0.1:8080/;' "$config"

if grep -Eq 'Content-Security-Policy|Strict-Transport-Security' "$config"; then
  echo 'unexpected security hardening in SEO-01F-B2 candidate' >&2
  exit 1
fi

echo 'PASS smoke-foodshop-http-test'
