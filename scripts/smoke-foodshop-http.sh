#!/bin/bash
set -Eeuo pipefail

base_url=${BASE_URL:-https://zozan-shop.ch}
curl_bin=${CURL_BIN:-curl}
resolve_ip=${SMOKE_RESOLVE_IP:-}

if [[ ! $base_url =~ ^https://([^/:]+)$ ]]; then
  echo "BASE_URL must be an HTTPS origin without a path: $base_url" >&2
  exit 64
fi

canonical_host=${BASH_REMATCH[1]}
canonical_origin="https://$canonical_host"
www_host="www.$canonical_host"
work=$(mktemp -d "${TMPDIR:-/tmp}/foodshop-http-smoke.XXXXXX")
trap 'rm -rf -- "$work"' EXIT

curl_options=(--silent --show-error --connect-timeout 5 --max-time 20)
if [[ -n $resolve_ip ]]; then
  curl_options+=(
    --resolve "$canonical_host:80:$resolve_ip"
    --resolve "$canonical_host:443:$resolve_ip"
    --resolve "$www_host:80:$resolve_ip"
    --resolve "$www_host:443:$resolve_ip"
  )
fi

headers="$work/headers"
body="$work/body"
status=
checks=0
permissions_policy='geolocation=(), camera=(), microphone=(), payment=(), usb=(), bluetooth=(), accelerometer=(), gyroscope=(), magnetometer=(), fullscreen=(), clipboard-read=(), clipboard-write=()'
csp_report_only="default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; script-src 'self'; script-src-attr 'none'; style-src 'self'; style-src-attr 'none'; img-src 'self' data:; font-src 'self' https://fonts.gstatic.com; connect-src 'self'; frame-src 'none'; media-src 'none'; worker-src 'self'; manifest-src 'self';"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

request() {
  local method=$1 url=$2
  local method_options=(-X "$method")
  if [[ $method == HEAD ]]; then
    method_options=(--head)
  fi
  : >"$headers"
  : >"$body"
  status=$(
    "$curl_bin" "${curl_options[@]}" "${method_options[@]}" -D "$headers" -o "$body" -w '%{http_code}' "$url"
  )
  checks=$((checks + 1))
}

header() {
  local name=$1
  awk -v wanted="$name" '
    BEGIN {
      # POSIX tolower() works with mawk; avoid gawk-only case-folding flags.
      wanted = tolower(wanted)
    }
    {
      line = $0
      sub(/\r$/, "", line)

      colon = index(line, ":")
      if (colon == 0) {
        next
      }

      key = substr(line, 1, colon - 1)
      if (tolower(key) == wanted) {
        value = substr(line, colon + 1)
        sub(/^[[:space:]]+/, "", value)
        print value
        exit
      }
    }
  ' "$headers"
}

header_count() {
  local name=$1
  awk -v wanted="$name" '
    BEGIN { wanted = tolower(wanted); count = 0 }
    {
      line = $0
      sub(/\r$/, "", line)
      colon = index(line, ":")
      if (colon > 0 && tolower(substr(line, 1, colon - 1)) == wanted) {
        count++
      }
    }
    END { print count }
  ' "$headers"
}

expect_status() {
  local expected=$1
  [[ $status == "$expected" ]] || fail "expected HTTP $expected, got $status"
}

expect_header_contains() {
  local name=$1 expected=$2 actual actual_lower expected_lower
  actual=$(header "$name")
  actual_lower=$(printf '%s' "$actual" | tr '[:upper:]' '[:lower:]')
  expected_lower=$(printf '%s' "$expected" | tr '[:upper:]' '[:lower:]')
  [[ $actual_lower == *"$expected_lower"* ]] || fail "$name does not contain '$expected' (got '$actual')"
}

expect_single_header_exact() {
  local name=$1 expected=$2 actual
  [[ $(header_count "$name") == 1 ]] || fail "$name must occur exactly once"
  actual=$(header "$name")
  [[ $actual == "$expected" ]] || fail "$name is '$actual', expected '$expected'"
}

expect_header_absent() {
  local name=$1
  [[ $(header_count "$name") == 0 ]] || fail "$name must be absent"
}

expect_common_security_headers() {
  expect_single_header_exact X-Content-Type-Options nosniff
  expect_single_header_exact Referrer-Policy strict-origin-when-cross-origin
  expect_single_header_exact Permissions-Policy "$permissions_policy"
  expect_single_header_exact X-Frame-Options DENY
  expect_header_absent Content-Security-Policy
}

expect_https_security_headers() {
  expect_common_security_headers
  expect_single_header_exact Strict-Transport-Security max-age=604800
}

expect_document_csp_report_only() {
  expect_single_header_exact Content-Security-Policy-Report-Only "$csp_report_only"
}

expect_no_csp_report_only() {
  expect_header_absent Content-Security-Policy-Report-Only
}

expect_body_contains() {
  local expected=$1
  grep -Fq -- "$expected" "$body" || fail "response body does not contain '$expected'"
}

expect_redirect() {
  local url=$1 destination=$2
  expect_redirect_method GET "$url" "$destination"
}

expect_redirect_method() {
  local method=$1 url=$2 destination=$3
  request "$method" "$url"
  expect_status 308
  [[ $(header Location) == "$destination" ]] || fail "$url redirects to '$(header Location)', expected '$destination'"
}

expect_redirect "http://$canonical_host/test?source=smoke" "$canonical_origin/test?source=smoke"
expect_common_security_headers
expect_no_csp_report_only
expect_header_absent Strict-Transport-Security
expect_redirect "http://$www_host/test?source=smoke" "$canonical_origin/test?source=smoke"
expect_common_security_headers
expect_no_csp_report_only
expect_header_absent Strict-Transport-Security
expect_redirect "https://$www_host/test?source=smoke" "$canonical_origin/test?source=smoke"
expect_https_security_headers
expect_no_csp_report_only
expect_redirect "$canonical_origin/?source=smoke" "$canonical_origin/fr/?source=smoke"
expect_https_security_headers
expect_no_csp_report_only
expect_redirect "$canonical_origin/contact?source=smoke" "$canonical_origin/fr/contact?source=smoke"
expect_https_security_headers
expect_no_csp_report_only
expect_redirect_method HEAD "$canonical_origin/?source=smoke" "$canonical_origin/fr/?source=smoke"
expect_https_security_headers
expect_no_csp_report_only
expect_redirect_method HEAD "$canonical_origin/contact?source=smoke" "$canonical_origin/fr/contact?source=smoke"
expect_https_security_headers
expect_no_csp_report_only

request POST "$canonical_origin/"
expect_status 405
expect_https_security_headers
expect_no_csp_report_only

request PUT "$canonical_origin/contact"
expect_status 405
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Allow POST

for language in fr de it en; do
  expect_redirect "$canonical_origin/$language?source=smoke" "$canonical_origin/$language/?source=smoke"
  expect_https_security_headers
  expect_no_csp_report_only
  expect_redirect "$canonical_origin/$language/contact/?source=smoke" "$canonical_origin/$language/contact?source=smoke"
  expect_https_security_headers
  expect_no_csp_report_only
done

for language in fr de it en; do
  for suffix in / /contact; do
    path="/$language$suffix"
    request GET "$canonical_origin$path"
    expect_status 200
    expect_https_security_headers
    expect_document_csp_report_only
    expect_header_contains Content-Type text/html
    expect_header_contains Cache-Control 'no-cache, must-revalidate'
    expect_body_contains "<link rel=\"canonical\" href=\"$canonical_origin$path\""
    expect_body_contains '<meta name="robots" content="index,follow">'
    expect_body_contains 'hreflang="x-default"'
    [[ $(grep -o 'hreflang=' "$body" | wc -l | tr -d ' ') == 5 ]] || fail "$path does not contain five alternates"
    expect_body_contains 'type="application/ld+json"'
  done
done

for path in /login /forgot-password /set-password /reset-password /shop /shop/cart /admin /admin/orders; do
  request GET "$canonical_origin$path"
  expect_status 200
  expect_https_security_headers
  expect_document_csp_report_only
  expect_header_contains Content-Type text/html
  expect_header_contains Cache-Control 'no-cache, must-revalidate'
  expect_header_contains X-Robots-Tag 'noindex, nofollow'
  expect_body_contains '<app-root'
done

for path in /es/ /tr/contact /does-not-exist /contact/captcha /shopfoo /adminfoo /404.html; do
  request GET "$canonical_origin$path"
  expect_status 404
  expect_https_security_headers
  expect_document_csp_report_only
  expect_header_contains Content-Type text/html
  expect_header_contains Cache-Control 'no-cache, must-revalidate'
  expect_header_contains X-Robots-Tag 'noindex, nofollow'
  expect_body_contains FoodShop
  expect_body_contains '<meta name="robots" content="noindex,nofollow">'
done

request GET "$canonical_origin/robots.txt"
expect_status 200
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Content-Type text/plain
expect_header_contains Cache-Control 'max-age=3600'
expect_body_contains 'Disallow: /api/'
expect_body_contains "Sitemap: $canonical_origin/sitemap.xml"

request GET "$canonical_origin/sitemap.xml"
expect_status 200
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Content-Type xml
expect_header_contains Cache-Control 'max-age=3600'
[[ $(grep -o '<url>' "$body" | wc -l | tr -d ' ') == 8 ]] || fail "sitemap does not contain eight URLs"
[[ $(grep -o '<xhtml:link ' "$body" | wc -l | tr -d ' ') == 40 ]] || fail "sitemap does not contain forty alternates"

request GET "$canonical_origin/fr/"
hashed_asset=$(grep -Eo '(src|href)="[^"/]+-[A-Z0-9]{8,}\.(js|css)"' "$body" | head -n 1 | cut -d '"' -f 2)
[[ -n $hashed_asset ]] || fail "could not discover a hashed frontend asset"
request GET "$canonical_origin/$hashed_asset"
expect_status 200
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Cache-Control 'max-age=31536000, immutable'

request GET "$canonical_origin/favicon.ico"
expect_status 200
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Cache-Control 'max-age=3600'

request GET "$canonical_origin/api/auth/me"
expect_status 401
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Content-Type application/json

request GET "$canonical_origin/api/does-not-exist"
expect_status 404
expect_https_security_headers
expect_no_csp_report_only
if grep -Fq '<app-root' "$body"; then
  fail "unknown API route fell through to Angular"
fi

request GET "$canonical_origin/api/contact/captcha"
expect_status 200
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Content-Type image/png
captcha_id=$(header X-FoodShop-Captcha-ID)
[[ $captcha_id =~ ^[A-Za-z0-9_-]{43}$ ]] || fail "CAPTCHA response has no valid opaque ID"

request POST "$canonical_origin/contact"
[[ $status != 3* ]] || fail "POST /contact was redirected"
expect_https_security_headers
expect_no_csp_report_only
expect_header_contains Content-Type application/json

for path in /health /ready /metrics/runtime; do
  request GET "$canonical_origin$path"
  expect_status 200
  expect_https_security_headers
  expect_no_csp_report_only
done

echo "PASS FoodShop HTTP smoke ($checks requests against $canonical_origin)"
