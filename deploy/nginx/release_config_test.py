import json
from pathlib import Path
import tempfile
import unittest

from deploy.nginx.render_release_config import (
    CURRENT_ROOT,
    DEFAULT_TEMPLATE,
    load_and_validate_artifacts,
    render_configs,
    validate_rendered_config,
)


RELEASE_A = "a" * 40
RELEASE_B = "b" * 40


class ReleaseConfigTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name)
        self.template = self.root / "foodshop.conf"
        report_only = (
            'add_header Content-Security-Policy-Report-Only "default-src \'self\';" always;'
        )
        locations = "\n".join(
            f"location = /document-{index} {{\n    {report_only}\n}}" for index in range(8)
        )
        self.template.write_text(
            f"server {{\n    {CURRENT_ROOT}\n{locations}\n}}\n", encoding="utf-8"
        )

    def tearDown(self):
        self.temporary.cleanup()

    def release(self, release_id=RELEASE_A):
        release = self.root / release_id
        browser = release / "browser"
        csp = release / "csp"
        browser.mkdir(parents=True)
        csp.mkdir()
        html = b"<!doctype html><html><body>FoodShop</body></html>"
        (browser / "index.csr.html").write_bytes(html)
        import hashlib

        digest = hashlib.sha256(html).hexdigest()
        source = f"index.csr.html\0{len(html)}\0{digest}\n".encode()
        fingerprint = hashlib.sha256(source).hexdigest()
        policy = "default-src 'self';"
        manifest = {
            "formatVersion": 1,
            "html": {
                "algorithm": "sha256(path\\0bytes\\0sha256\\n)",
                "fingerprint": fingerprint,
                "files": [
                    {"path": "index.csr.html", "bytes": len(html), "sha256": digest}
                ],
            },
            "executableScripts": {"groups": []},
            "dataScripts": {"groups": []},
            "eventHandlers": 0,
            "styleAttributes": 0,
            "policy": policy,
        }
        (csp / "csp-manifest.json").write_text(
            json.dumps(manifest, indent=2) + "\n", encoding="utf-8"
        )
        (csp / "csp-enforcement.conf").write_text(
            f'add_header Content-Security-Policy "{policy}" always;\n', encoding="utf-8"
        )
        return release, manifest

    def test_renders_paired_immutable_enforcement_and_report_only_configs(self):
        release, manifest = self.release()
        enforcement, report_only = render_configs(
            RELEASE_A, release, self.root / "rendered", self.template
        )
        enforced = enforcement.read_text(encoding="utf-8")
        rollback = report_only.read_text(encoding="utf-8")
        immutable_root = f"root /srv/foodshop/client/releases/{RELEASE_A}/browser;"
        immutable_include = (
            f"include /srv/foodshop/client/releases/{RELEASE_A}/csp/csp-enforcement.conf;"
        )
        self.assertEqual(enforced.count(immutable_root), 1)
        self.assertEqual(enforced.count(immutable_include), 8)
        self.assertNotIn("Content-Security-Policy-Report-Only", enforced)
        self.assertEqual(rollback.count(immutable_root), 1)
        self.assertEqual(rollback.count("Content-Security-Policy-Report-Only"), 8)
        self.assertNotIn(immutable_include, rollback)
        self.assertNotIn(CURRENT_ROOT, enforced + rollback)
        validate_rendered_config(enforcement, RELEASE_A, manifest, enforcement=True)
        validate_rendered_config(report_only, RELEASE_A, manifest, enforcement=False)

    def test_real_template_preserves_http2_gzip_range_and_release_contract(self):
        release, manifest = self.release()
        enforcement, report_only = render_configs(
            RELEASE_A, release, self.root / "real-rendered", DEFAULT_TEMPLATE
        )
        immutable_root = f"root /srv/foodshop/client/releases/{RELEASE_A}/browser;"
        immutable_include = (
            f"include /srv/foodshop/client/releases/{RELEASE_A}/csp/csp-enforcement.conf;"
        )

        for rendered in (enforcement, report_only):
            config = rendered.read_text(encoding="utf-8")
            self.assertEqual(config.count("http2 on;"), 1)
            self.assertEqual(config.count(immutable_root), 1)
            self.assertEqual(config.count("gzip on;"), 1)
            self.assertEqual(config.count("gzip_vary on;"), 1)
            self.assertEqual(config.count("gzip_min_length 1024;"), 1)
            self.assertEqual(config.count("gzip_comp_level 5;"), 1)
            self.assertEqual(
                config.count("gzip_proxied expired no-cache no-store private auth;"),
                1,
            )
            self.assertIn("application/javascript", config)
            self.assertIn("application/json", config)
            self.assertIn("image/svg+xml", config)
            self.assertEqual(
                config.count("default_type application/manifest+json;"),
                1,
            )
            self.assertEqual(config.count("location = /manifest.webmanifest"), 1)
            self.assertEqual(config.count("if ($http_range)"), 1)
            self.assertEqual(config.count("gzip off;"), 1)
            self.assertEqual(config.count("client_max_body_size 6m;"), 1)
            self.assertGreaterEqual(config.count("proxy_http_version 1.1;"), 2)

        enforced = enforcement.read_text(encoding="utf-8")
        rollback = report_only.read_text(encoding="utf-8")
        self.assertEqual(enforced.count(immutable_include), 8)
        self.assertNotIn("Content-Security-Policy-Report-Only", enforced)
        self.assertEqual(rollback.count("Content-Security-Policy-Report-Only"), 8)
        self.assertNotIn(immutable_include, rollback)
        validate_rendered_config(enforcement, RELEASE_A, manifest, enforcement=True)
        validate_rendered_config(report_only, RELEASE_A, manifest, enforcement=False)

    def test_old_and_new_worker_configs_each_keep_a_coherent_root_and_policy(self):
        old_release, _ = self.release(RELEASE_A)
        new_release, _ = self.release(RELEASE_B)
        old_config, _ = render_configs(
            RELEASE_A, old_release, self.root / "old", self.template
        )
        new_config, _ = render_configs(
            RELEASE_B, new_release, self.root / "new", self.template
        )
        old = old_config.read_text(encoding="utf-8")
        new = new_config.read_text(encoding="utf-8")
        self.assertNotIn(RELEASE_B, old)
        self.assertNotIn(RELEASE_A, new)
        self.assertEqual(old.count(RELEASE_A), 10)  # marker, root and eight includes
        self.assertEqual(new.count(RELEASE_B), 10)

    def test_rejects_release_id_root_or_manifest_drift(self):
        release, manifest = self.release()
        with self.assertRaisesRegex(ValueError, "full lowercase"):
            render_configs("current", release, self.root / "bad", self.template)

        with self.assertRaisesRegex(ValueError, "directory name"):
            render_configs(RELEASE_B, release, self.root / "mismatch", self.template)

        enforcement, _ = render_configs(
            RELEASE_A, release, self.root / "rendered", self.template
        )
        enforcement.write_text(
            enforcement.read_text(encoding="utf-8").replace(RELEASE_A, RELEASE_B, 1),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(ValueError, "root|release ID|fingerprint"):
            validate_rendered_config(enforcement, RELEASE_A, manifest, enforcement=True)

        (release / "browser" / "index.csr.html").write_text("drift", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "inventory"):
            load_and_validate_artifacts(release)

    def test_rejects_unknown_script_kinds_and_inline_attributes_in_manifest(self):
        release, _ = self.release()
        manifest_path = release / "csp" / "csp-manifest.json"
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        manifest["executableScripts"]["groups"] = [{"kind": "unknown"}]
        manifest_path.write_text(json.dumps(manifest), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "unknown executable"):
            load_and_validate_artifacts(release)

        release, _ = self.release(RELEASE_B)
        manifest_path = release / "csp" / "csp-manifest.json"
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        manifest["styleAttributes"] = 1
        manifest_path.write_text(json.dumps(manifest), encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "forbidden inline attributes"):
            load_and_validate_artifacts(release)


if __name__ == "__main__":
    unittest.main()
