from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[2]
CONFIG = (ROOT / "deploy" / "nginx" / "foodshop.conf").read_text(encoding="utf-8")
SMOKE = (ROOT / "scripts" / "smoke-foodshop-http.sh").read_text(encoding="utf-8")

PERMISSIONS_POLICY = (
    "geolocation=(), camera=(), microphone=(), payment=(), usb=(), bluetooth=(), "
    "accelerometer=(), gyroscope=(), magnetometer=(), fullscreen=(), "
    "clipboard-read=(), clipboard-write=()"
)
COMMON_SECURITY_HEADERS = (
    'add_header X-Content-Type-Options "nosniff" always;',
    'add_header Referrer-Policy "strict-origin-when-cross-origin" always;',
    f'add_header Permissions-Policy "{PERMISSIONS_POLICY}" always;',
    'add_header X-Frame-Options "DENY" always;',
)
HSTS_HEADER = 'add_header Strict-Transport-Security "max-age=604800" always;'
CSP_REPORT_ONLY_POLICY = (
    "default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; "
    "form-action 'self'; script-src 'self'; script-src-attr 'none'; style-src 'self'; "
    "style-src-attr 'none'; img-src 'self' data:; font-src 'self' "
    "https://fonts.gstatic.com; connect-src 'self'; frame-src 'none'; media-src 'none'; "
    "worker-src 'self'; manifest-src 'self';"
)
CSP_REPORT_ONLY_HEADER = (
    f'add_header Content-Security-Policy-Report-Only "{CSP_REPORT_ONLY_POLICY}" always;'
)
PRODUCT_IMAGE_BYTES = 5 * 1024 * 1024
PRODUCT_IMAGE_REQUEST_BYTES = PRODUCT_IMAGE_BYTES + 64 * 1024
NGINX_API_BODY_BYTES = 6 * 1024 * 1024


def directive_blocks(directive: str) -> list[str]:
    """Return balanced Nginx blocks beginning with a line-level directive."""
    pattern = re.compile(rf"^\s*{re.escape(directive)}\b[^{{]*\{{", re.MULTILINE)
    blocks = []
    for match in pattern.finditer(CONFIG):
        depth = 0
        for index in range(CONFIG.find("{", match.start()), len(CONFIG)):
            if CONFIG[index] == "{":
                depth += 1
            elif CONFIG[index] == "}":
                depth -= 1
                if depth == 0:
                    blocks.append(CONFIG[match.start() : index + 1])
                    break
    return blocks


def route(method: str, path: str) -> str:
    if path == "/":
        return "redirect-home" if method in {"GET", "HEAD"} else "method-not-allowed"
    if path == "/contact":
        return "redirect-contact" if method in {"GET", "HEAD"} else "go-contact"
    if path.startswith("/api/"):
        return "api"
    if path in {"/health", "/ready", "/metrics/runtime"}:
        return "operations"
    if re.fullmatch(r"/(?:fr|de|it|en)/?", path):
        return "public-home"
    if re.fullmatch(r"/(?:fr|de|it|en)/contact/?", path):
        return "public-contact"
    if path in {"/login", "/forgot-password", "/set-password", "/reset-password"}:
        return "csr"
    if re.fullmatch(r"/(?:shop|admin)(?:/.*)?", path):
        return "csr"
    return "not-found"


class NginxCandidateTest(unittest.TestCase):
    def test_config_is_balanced_and_uses_the_audited_runtime(self):
        self.assertEqual(CONFIG.count("{"), CONFIG.count("}"))
        self.assertIn("root /srv/foodshop/client/current;", CONFIG)
        self.assertNotRegex(CONFIG, r"\bindex\s+index\.html")
        self.assertIn("proxy_pass http://127.0.0.1:8080/;", CONFIG)
        self.assertIn("/etc/letsencrypt/live/zozan-shop.ch/fullchain.pem", CONFIG)
        self.assertIn("/etc/letsencrypt/live/zozan-shop.ch/privkey.pem", CONFIG)

    def test_canonical_hosts_redirect_in_one_hop(self):
        self.assertRegex(
            CONFIG,
            r"listen 80;[\s\S]*?server_name zozan-shop\.ch www\.zozan-shop\.ch;[\s\S]*?return 308 https://zozan-shop\.ch\$request_uri;",
        )
        self.assertRegex(
            CONFIG,
            r"server_name www\.zozan-shop\.ch;[\s\S]*?return 308 https://zozan-shop\.ch\$request_uri;",
        )

    def test_http2_is_enabled_only_on_the_canonical_https_server(self):
        servers = directive_blocks("server")
        http_server = next(block for block in servers if "listen 80;" in block)
        www_server = next(
            block for block in servers if "server_name www.zozan-shop.ch;" in block
        )
        canonical = next(
            block
            for block in servers
            if "listen 443 ssl;" in block and "server_name zozan-shop.ch;" in block
        )

        self.assertEqual(CONFIG.count("http2 on;"), 1)
        self.assertEqual(canonical.count("http2 on;"), 1)
        self.assertNotIn("http2 on;", http_server)
        self.assertNotIn("http2 on;", www_server)
        self.assertEqual(canonical.count("listen 443 ssl;"), 1)
        self.assertEqual(canonical.count("listen [::]:443 ssl;"), 1)
        self.assertNotRegex(CONFIG, r"(?m)^\s*listen\s+[^;]*\bhttp2\b[^;]*;")
        self.assertNotRegex(CONFIG, r"(?m)^\s*h2c\b")
        self.assertNotRegex(CONFIG, r"(?m)^\s*http3\b")
        self.assertNotRegex(CONFIG, r"(?m)^\s*listen\s+[^;]*\bquic\b[^;]*;")
        self.assertNotRegex(CONFIG, r"(?m)^\s*listen\s+[^;]*\breuseport\b[^;]*;")

        locations = directive_blocks("location")
        api = next(
            block for block in locations if block.lstrip().startswith("location /api/")
        )
        self.assertEqual(api.count("proxy_http_version 1.1;"), 1)

    def test_route_matrix_and_segment_boundaries(self):
        cases = {
            ("GET", "/"): "redirect-home",
            ("POST", "/"): "method-not-allowed",
            ("GET", "/contact"): "redirect-contact",
            ("POST", "/contact"): "go-contact",
            ("GET", "/api/auth/me"): "api",
            ("GET", "/fr/"): "public-home",
            ("GET", "/de/contact"): "public-contact",
            ("GET", "/login"): "csr",
            ("GET", "/shop"): "csr",
            ("GET", "/shop/cart"): "csr",
            ("GET", "/admin/orders"): "csr",
            ("GET", "/shopfoo"): "not-found",
            ("GET", "/adminfoo"): "not-found",
            ("GET", "/contact/captcha"): "not-found",
            ("GET", "/es/"): "not-found",
        }
        for request, expected in cases.items():
            self.assertEqual(route(*request), expected, request)
        self.assertIn(r"location ~ ^/(shop|admin)(?:/.*)?$", CONFIG)

    def test_prerender_csr_and_404_contract(self):
        self.assertEqual(CONFIG.count("try_files /$1/index.html =404;"), 1)
        self.assertEqual(CONFIG.count("try_files /$1/contact/index.html =404;"), 1)
        self.assertEqual(CONFIG.count("try_files /index.csr.html =404;"), 5)
        self.assertIn("error_page 404 =404 /__foodshop_404;", CONFIG)
        self.assertRegex(CONFIG, r"location = /__foodshop_404\s*\{\s*internal;")
        self.assertIn("try_files /404.html =404;", CONFIG)
        self.assertNotIn("location = /contact/captcha", CONFIG)

    def test_headers_cache_and_scope(self):
        self.assertEqual(CONFIG.count('X-Robots-Tag "noindex, nofollow"'), 6)
        self.assertIn('Cache-Control "no-cache, must-revalidate"', CONFIG)
        self.assertIn('Cache-Control "public, max-age=31536000, immutable"', CONFIG)
        self.assertIn('Cache-Control "public, max-age=3600, must-revalidate"', CONFIG)

    def test_webmanifest_has_an_exact_mime_override_without_replacing_global_types(self):
        manifest_blocks = [
            block
            for block in directive_blocks("location")
            if block.lstrip().startswith("location = /manifest.webmanifest")
        ]
        self.assertEqual(len(manifest_blocks), 1)
        manifest = manifest_blocks[0]
        self.assertIn("try_files /manifest.webmanifest =404;", manifest)
        self.assertEqual(manifest.count("default_type application/manifest+json;"), 1)
        self.assertEqual(
            manifest.count('add_header Cache-Control "no-cache, must-revalidate" always;'),
            1,
        )
        for header in (*COMMON_SECURITY_HEADERS, HSTS_HEADER):
            self.assertEqual(manifest.count(header), 1)

        # A local `types` block would replace the inherited mime.types mapping
        # and could regress HTML, JS, CSS, SVG, PNG, JSON or XML responses.
        self.assertNotRegex(CONFIG, r"(?m)^\s*types\s*\{")
        self.assertEqual(CONFIG.count("default_type application/manifest+json;"), 1)

    def test_low_risk_security_headers_cover_http_and_https(self):
        servers = directive_blocks("server")
        self.assertEqual(len(servers), 3)
        http_server = next(block for block in servers if "listen 80;" in block)
        https_servers = [block for block in servers if "listen 443 ssl;" in block]
        self.assertEqual(len(https_servers), 2)

        for header in COMMON_SECURITY_HEADERS:
            self.assertEqual(http_server.count(header), 1)
            for server in https_servers:
                server_scope = server.split("\n    location", 1)[0]
                self.assertEqual(server_scope.count(header), 1)
        self.assertNotIn(HSTS_HEADER, http_server)
        for server in https_servers:
            server_scope = server.split("\n    location", 1)[0]
            self.assertEqual(server_scope.count(HSTS_HEADER), 1)

    def test_location_add_header_inheritance_is_repeated_explicitly(self):
        local_header_blocks = [
            block for block in directive_blocks("location") if "add_header " in block
        ]
        self.assertGreater(len(local_header_blocks), 0)
        for block in local_header_blocks:
            for header in (*COMMON_SECURITY_HEADERS, HSTS_HEADER):
                self.assertEqual(block.count(header), 1)

    def test_hsts_is_short_lived_and_enforcement_csp_remains_absent(self):
        self.assertIn(HSTS_HEADER, CONFIG)
        self.assertNotRegex(CONFIG.lower(), r"includesubdomains|\bpreload\b")
        self.assertNotRegex(CONFIG, r"add_header\s+Content-Security-Policy\s")

    def test_report_only_csp_is_exact_and_has_no_reporting_or_unsafe_sources(self):
        self.assertEqual(CONFIG.count(CSP_REPORT_ONLY_HEADER), 8)
        for forbidden in (
            "'unsafe-inline'",
            "'unsafe-eval'",
            "report-uri",
            "report-to",
            "Reporting-Endpoints",
        ):
            self.assertNotIn(forbidden, CONFIG)
        self.assertNotRegex(CSP_REPORT_ONLY_POLICY, r"(?:^|\s)\*(?:;|\s|$)")
        self.assertNotRegex(CSP_REPORT_ONLY_POLICY, r"(?:^|\s)https:(?:;|\s|$)")
        self.assertNotRegex(CSP_REPORT_ONLY_POLICY, r"(?:^|\s)blob:(?:;|\s|$)")

    def test_report_only_csp_covers_documents_but_not_non_document_responses(self):
        location_blocks = directive_blocks("location")
        document_markers = (
            "try_files /$1/index.html =404;",
            "try_files /$1/contact/index.html =404;",
            "try_files /index.csr.html =404;",
            "try_files /404.html =404;",
        )
        document_blocks = [
            block for block in location_blocks if any(marker in block for marker in document_markers)
        ]
        self.assertEqual(len(document_blocks), 8)
        for block in document_blocks:
            self.assertEqual(block.count(CSP_REPORT_ONLY_HEADER), 1)

        for block in location_blocks:
            if block not in document_blocks:
                self.assertNotIn(CSP_REPORT_ONLY_HEADER, block)

        for server in directive_blocks("server"):
            server_scope = server.split("\n    location", 1)[0]
            self.assertNotIn(CSP_REPORT_ONLY_HEADER, server_scope)

    def test_nginx_owns_one_browser_facing_nosniff_header(self):
        canonical = next(
            block
            for block in directive_blocks("server")
            if "listen 443 ssl;" in block and "server_name zozan-shop.ch;" in block
        )
        self.assertIn("proxy_hide_header X-Content-Type-Options;", canonical)

    def test_gzip_is_scoped_to_the_canonical_https_server(self):
        servers = directive_blocks("server")
        canonical = next(
            block
            for block in servers
            if "listen 443 ssl;" in block and "server_name zozan-shop.ch;" in block
        )
        other_servers = [block for block in servers if block != canonical]

        self.assertEqual(canonical.count("gzip on;"), 1)
        self.assertEqual(canonical.count("gzip_vary on;"), 1)
        self.assertEqual(canonical.count("gzip_min_length 1024;"), 1)
        self.assertEqual(canonical.count("gzip_comp_level 5;"), 1)
        self.assertEqual(
            canonical.count("gzip_proxied expired no-cache no-store private auth;"),
            1,
        )

        gzip_types = re.findall(r"\bgzip_types\s+([^;]+);", canonical)
        self.assertEqual(len(gzip_types), 1)
        self.assertEqual(
            gzip_types[0].split(),
            [
                "text/css",
                "text/plain",
                "text/xml",
                "application/javascript",
                "application/json",
                "image/svg+xml",
            ],
        )
        for forbidden in (
            "text/html",
            "image/jpeg",
            "image/png",
            "image/x-icon",
            "font/woff",
            "font/woff2",
        ):
            self.assertNotIn(forbidden, gzip_types[0].split())

        for server in other_servers:
            self.assertNotRegex(server, r"\bgzip(?:_|\s)")

    def test_fingerprinted_asset_regex_is_quoted_and_keeps_its_scope(self):
        match = re.search(
            r'location\s+~\*\s+"([^"\n]*\{8,\}[^"\n]*)"\s*\{',
            CONFIG,
        )
        self.assertIsNotNone(match, "fingerprinted asset regex must be quoted")

        range_guard_end = CONFIG.index("try_files $uri =404;", match.end())
        range_guard = CONFIG[match.end() : range_guard_end]
        self.assertEqual(CONFIG.count("if ($http_range)"), 1)
        self.assertEqual(CONFIG.count("gzip off;"), 1)
        self.assertRegex(
            range_guard,
            r"if \(\$http_range\)\s*\{\s*gzip off;\s*\}",
        )

        # Python can check the route semantics, but only nginx -t can validate
        # that the production Nginx parser accepts the configuration syntax.
        pattern = re.compile(match.group(1))
        for path in ("/main-3KXQU2TN.js", "/styles-NNLVLSZR.css"):
            self.assertIsNotNone(pattern.fullmatch(path), path)
        for path in (
            "/main.js",
            "/styles.css",
            "/fr/index.html",
            "/robots.txt",
            "/sitemap.xml",
        ):
            self.assertIsNone(pattern.fullmatch(path), path)

    def test_operational_endpoints_remain_public(self):
        for path in ("/health", "/ready", "/metrics/runtime"):
            self.assertIn(f"location = {path}", CONFIG)

    def test_api_transport_limit_covers_product_image_multipart_request(self):
        image_blocks = [
            block
            for block in directive_blocks("location")
            if "^/api/admin/products/[0-9]+/image$" in block
        ]
        self.assertEqual(len(image_blocks), 1)
        self.assertEqual(
            re.findall(r"\bclient_max_body_size\s+[^;]+;", CONFIG),
            ["client_max_body_size 6m;"],
        )
        self.assertEqual(CONFIG.count("client_max_body_size 6m;"), 1)
        self.assertEqual(image_blocks[0].count("client_max_body_size 6m;"), 1)
        self.assertIn("rewrite ^/api/(.*)$ /$1 break;", image_blocks[0])
        self.assertIn("proxy_pass http://127.0.0.1:8080;", image_blocks[0])
        self.assertEqual(image_blocks[0].count("proxy_http_version 1.1;"), 1)

        pattern = re.compile(r"^/api/admin/products/[0-9]+/image$")
        for path in ("/api/admin/products/1/image", "/api/admin/products/9223372036854775807/image"):
            self.assertIsNotNone(pattern.fullmatch(path), path)
        for path in (
            "/api/admin/products/import",
            "/api/admin/products/1",
            "/api/admin/products/1/image/",
            "/admin/products/1/image",
        ):
            self.assertIsNone(pattern.fullmatch(path), path)

        # Nginx owns a narrow transport ceiling. Go still owns both its total
        # multipart request limit and the exact 5 MiB image-file limit.
        self.assertLess(PRODUCT_IMAGE_BYTES, PRODUCT_IMAGE_REQUEST_BYTES)
        self.assertLess(PRODUCT_IMAGE_REQUEST_BYTES, NGINX_API_BODY_BYTES)
        self.assertEqual(NGINX_API_BODY_BYTES - PRODUCT_IMAGE_REQUEST_BYTES, 960 * 1024)

        for block in directive_blocks("location"):
            if block != image_blocks[0]:
                self.assertNotIn("client_max_body_size", block)

    def test_smoke_script_covers_the_release_contract(self):
        for value in (
            'expect_redirect "http://$www_host/',
            "/forgot-password",
            "/api/auth/me",
            "/api/contact/captcha",
            "/contact/captcha",
            "/shopfoo",
            "/adminfoo",
            "X-Robots-Tag",
            "no-cache, must-revalidate",
            "max-age=31536000, immutable",
            "X-Content-Type-Options",
            "Referrer-Policy",
            "Permissions-Policy",
            "X-Frame-Options",
            "Strict-Transport-Security",
            "Content-Security-Policy-Report-Only",
        ):
            self.assertIn(value, SMOKE)


if __name__ == "__main__":
    unittest.main()
