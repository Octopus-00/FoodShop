from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[1]
CADDYFILE = (ROOT / "deploy" / "Caddyfile").read_text(encoding="utf-8")
ROUTER = (ROOT / "api" / "internal" / "http" / "router.go").read_text(encoding="utf-8")

API_PREFIXES = ("/auth", "/catalog", "/admin", "/orders", "/profile", "/shop")
PRIVATE_INFRASTRUCTURE_PATHS = ("/health", "/ready", "/metrics/runtime")


def in_api_space(path: str) -> bool:
    return path == "/contact" or any(path == prefix or path.startswith(prefix + "/") for prefix in API_PREFIXES)


def in_private_infrastructure_space(path: str) -> bool:
    return path in PRIVATE_INFRASTRUCTURE_PATHS or path == "/debug" or path.startswith("/debug/")


def target(method: str, path: str, accept: str = "") -> str:
    if in_private_infrastructure_space(path):
        return "private"
    if in_api_space(path) and method not in {"GET", "HEAD"}:
        return "api"
    if in_api_space(path) and "text/html" not in accept.lower():
        return "api"
    if method in {"GET", "HEAD"} and (path == "/" or "text/html" in accept.lower()):
        return "spa"
    return "not_found"


class CaddyConfigTest(unittest.TestCase):
    def test_domain_upstream_and_dist_are_explicit(self):
        self.assertIn("{$FOODSHOP_DOMAIN}", CADDYFILE)
        self.assertIn("{$FOODSHOP_ANGULAR_ROOT:/srv/foodshop/client/dist/foodshop-client/browser}", CADDYFILE)
        self.assertIn("reverse_proxy 127.0.0.1:8080", CADDYFILE)

    def test_every_go_route_belongs_to_declared_api_space(self):
        routes = re.findall(r'mux\.Handle(?:Func)?\("([A-Z]+) ([^" ]+)', ROUTER)
        self.assertGreater(len(routes), 50)
        for method, path in routes:
            if path in PRIVATE_INFRASTRUCTURE_PATHS:
                continue
            self.assertTrue(in_api_space(path), f"unclassified Go route: {method} {path}")

        matcher = "path /auth /auth/* /catalog /catalog/* /contact /admin /admin/* /orders /orders/* /profile /profile/* /shop /shop/*"
        self.assertEqual(CADDYFILE.count(matcher), 2)

    def test_route_matrix(self):
        cases = {
            ("GET", "/", "text/html"): "spa",
            ("GET", "/contact", "text/html"): "spa",
            ("POST", "/contact", "text/html"): "api",
            ("GET", "/admin/orders", "text/html"): "spa",
            ("GET", "/admin/orders", "application/json"): "api",
            ("GET", "/admin/unknown-api", "application/json"): "api",
            ("GET", "/shop/cart", "text/html"): "spa",
            ("GET", "/shop/company-status", "application/json"): "api",
            ("GET", "/orders", "text/html"): "spa",
            ("GET", "/orders", "application/json"): "api",
            ("GET", "/profile", "text/html"): "spa",
            ("GET", "/profile", "application/json"): "api",
            ("GET", "/health", "application/json"): "private",
            ("GET", "/ready", "application/json"): "private",
            ("GET", "/metrics/runtime", "application/json"): "private",
        ("GET", "/debug", "text/html"): "private",
        ("GET", "/debug/pprof", "text/html"): "private",
        ("GET", "/debug/pprof/", "text/html"): "private",
        ("GET", "/debug/pprof/heap", "application/octet-stream"): "private",
        }
        for request, expected in cases.items():
            self.assertEqual(target(*request), expected, request)

    def test_proxy_replaces_spoofable_client_headers(self):
        for directive in (
            "header_up -X-Forwarded-For",
            "header_up -Forwarded",
            "header_up X-Real-IP {remote_host}",
        ):
            self.assertIn(directive, CADDYFILE)
        self.assertNotIn("header_up -X-Real-IP", CADDYFILE)

    def test_security_headers_and_csp(self):
        for value in (
            'Strict-Transport-Security "max-age=86400"',
            'X-Content-Type-Options "nosniff"',
            'X-Frame-Options "DENY"',
            'Referrer-Policy "strict-origin-when-cross-origin"',
            'Permissions-Policy "camera=(), microphone=(), geolocation=()"',
            "default-src 'self'",
            "font-src 'self' https://fonts.gstatic.com",
            "connect-src 'self' https://fonts.gstatic.com",
            "style-src 'self' 'unsafe-inline'",
            "script-src 'self' 'unsafe-hashes' 'sha256-MhtPZXr7+LpJUY5qtMutB+qWfQtMaPccfe7QXtCcEYc='",
        ):
            self.assertIn(value, CADDYFILE)
        self.assertNotIn("unsafe-eval", CADDYFILE)
        self.assertEqual(CADDYFILE.count("import foodshop_security_headers"), 3)
        self.assertIn("http://{$FOODSHOP_DOMAIN}", CADDYFILE)
        self.assertIn("redir https://{host}{uri} 308", CADDYFILE)

    def test_cache_and_limits(self):
        self.assertIn('Cache-Control "public, max-age=31536000, immutable"', CADDYFILE)
        self.assertIn('Cache-Control "no-cache, must-revalidate"', CADDYFILE)
        self.assertIn("max_size 6MB", CADDYFILE)
        self.assertIn("max_size 8MB", CADDYFILE)
        self.assertIn("max_size 64KB", CADDYFILE)
        self.assertIn("path /admin/products/*/image /admin/settings/seller/logo", CADDYFILE)
        self.assertIn("path /admin/products/import/validate", CADDYFILE)
        self.assertRegex(
            CADDYFILE,
            r"@product_import_apply\s*\{\s*method PUT\s*path /admin/products/import\s*\}",
        )
        self.assertEqual(CADDYFILE.count("max_size 8MB"), 2)
        self.assertNotRegex(CADDYFILE, r"header_down\s+Cache-Control")

    def test_transport_boundaries_and_neutral_errors(self):
        private_matcher = "@private_infrastructure path /health /ready /metrics/runtime /debug /debug/*"
        self.assertEqual(CADDYFILE.count(private_matcher), 2)
        for value in (
            "read_header 5s",
            "read_body 2m",
            "write 3m",
            "idle 1m",
            "max_header_size 32KB",
            "dial_timeout 5s",
            "response_header_timeout 3m",
            "protocols h1 h2",
            "protocols tls1.2 tls1.3",
            "encode zstd gzip",
            private_matcher,
            "handle @private_infrastructure",
            "handle_errors 502 503 504",
            'respond "Service temporairement indisponible." {err.status_code}',
        ):
            self.assertIn(value, CADDYFILE)


if __name__ == "__main__":
    unittest.main()
