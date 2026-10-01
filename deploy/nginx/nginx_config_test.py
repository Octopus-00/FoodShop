from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[2]
CONFIG = (ROOT / "deploy" / "nginx" / "foodshop.conf").read_text(encoding="utf-8")
SMOKE = (ROOT / "scripts" / "smoke-foodshop-http.sh").read_text(encoding="utf-8")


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
        self.assertNotIn("Content-Security-Policy", CONFIG)
        self.assertNotIn("Strict-Transport-Security", CONFIG)

    def test_fingerprinted_asset_regex_is_quoted_and_keeps_its_scope(self):
        match = re.search(
            r'location\s+~\*\s+"([^"\n]*\{8,\}[^"\n]*)"\s*\{',
            CONFIG,
        )
        self.assertIsNotNone(match, "fingerprinted asset regex must be quoted")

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
        ):
            self.assertIn(value, SMOKE)


if __name__ == "__main__":
    unittest.main()
