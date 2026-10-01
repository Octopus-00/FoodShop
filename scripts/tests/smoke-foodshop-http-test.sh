#!/bin/bash
set -Eeuo pipefail

root=$(cd -- "$(dirname -- "$0")/../.." && pwd -P)
script="$root/scripts/smoke-foodshop-http.sh"
config="$root/deploy/nginx/foodshop.conf"

bash -n "$script"

grep -Fq 'BASE_URL' "$script"
grep -Fq 'SMOKE_RESOLVE_IP' "$script"
grep -Fq 'method_options=(--head)' "$script"
grep -Fq '/api/contact/captcha' "$script"
grep -Fq '/contact/captcha' "$script"
grep -Fq '/shopfoo' "$script"
grep -Fq '/adminfoo' "$script"
grep -Fq 'max-age=31536000, immutable' "$script"
grep -Fq 'X-Robots-Tag' "$script"

grep -Fq 'root /srv/foodshop/client/current;' "$config"
grep -Fq 'error_page 404 =404 /__foodshop_404;' "$config"
grep -Fq 'proxy_pass http://127.0.0.1:8080/;' "$config"

if grep -Eq 'Content-Security-Policy|Strict-Transport-Security' "$config"; then
  echo 'unexpected security hardening in SEO-01F-B2 candidate' >&2
  exit 1
fi

echo 'PASS smoke-foodshop-http-test'
