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
eval "$(sed -n '/^header_count() {/,/^}/p' "$script")"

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

{
  printf 'X-Content-Type-Options: nosniff\r\n'
  printf 'x-content-type-options: nosniff\r\n'
} >"$headers"
[[ $(header_count X-Content-Type-Options) == 2 ]]

grep -Fq 'BASE_URL' "$script"
grep -Fq 'SMOKE_RESOLVE_IP' "$script"
grep -Fq 'method_options=(--head)' "$script"
grep -Fq '/api/contact/captcha' "$script"
grep -Fq '/contact/captcha' "$script"
grep -Fq '/shopfoo' "$script"
grep -Fq '/adminfoo' "$script"
grep -Fq 'max-age=31536000, immutable' "$script"
grep -Fq 'X-Robots-Tag' "$script"
grep -Fq 'expect_single_header_exact X-Content-Type-Options nosniff' "$script"
grep -Fq 'expect_single_header_exact Referrer-Policy strict-origin-when-cross-origin' "$script"
grep -Fq 'expect_single_header_exact Permissions-Policy "$permissions_policy"' "$script"
grep -Fq 'expect_single_header_exact X-Frame-Options DENY' "$script"
grep -Fq 'expect_single_header_exact Strict-Transport-Security max-age=604800' "$script"
grep -Fq 'expect_header_absent Content-Security-Policy' "$script"
grep -Fq 'expect_single_header_exact Content-Security-Policy-Report-Only "$csp_report_only"' "$script"
grep -Fq 'expect_document_csp_report_only' "$script"
grep -Fq 'expect_no_csp_report_only' "$script"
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
grep -Fq 'proxy_hide_header X-Content-Type-Options;' "$config"
grep -Fq 'add_header X-Content-Type-Options "nosniff" always;' "$config"
grep -Fq 'add_header Referrer-Policy "strict-origin-when-cross-origin" always;' "$config"
grep -Fq 'add_header Permissions-Policy "geolocation=(), camera=(), microphone=(), payment=(), usb=(), bluetooth=(), accelerometer=(), gyroscope=(), magnetometer=(), fullscreen=(), clipboard-read=(), clipboard-write=()" always;' "$config"
grep -Fq 'add_header X-Frame-Options "DENY" always;' "$config"
grep -Fq 'add_header Strict-Transport-Security "max-age=604800" always;' "$config"
report_only='add_header Content-Security-Policy-Report-Only "default-src '\''self'\''; base-uri '\''self'\''; object-src '\''none'\''; frame-ancestors '\''none'\''; form-action '\''self'\''; script-src '\''self'\''; script-src-attr '\''none'\''; style-src '\''self'\''; style-src-attr '\''none'\''; img-src '\''self'\'' data:; font-src '\''self'\'' https://fonts.gstatic.com; connect-src '\''self'\''; frame-src '\''none'\''; media-src '\''none'\''; worker-src '\''self'\''; manifest-src '\''self'\'';" always;'
[[ $(grep -Fc "$report_only" "$config") == 8 ]]

if grep -Eq 'add_header[[:space:]]+Content-Security-Policy[[:space:]]' "$config"; then
  echo 'CSP enforcement must remain absent from SEC-HTTP-01C-A' >&2
  exit 1
fi
if grep -Eiq "unsafe-inline|unsafe-eval|report-uri|report-to|Reporting-Endpoints" "$config"; then
  echo 'unsafe or reporting CSP directive found in SEC-HTTP-01C-A' >&2
  exit 1
fi
if grep -Eiq 'includeSubDomains|\bpreload\b' "$config"; then
  echo 'HSTS includeSubDomains/preload must remain absent from SEC-HTTP-01B' >&2
  exit 1
fi

echo 'PASS smoke-foodshop-http-test'
