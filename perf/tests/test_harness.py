import json
import os
import pathlib
import sys
import tempfile
import unittest

PERF_ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PERF_ROOT / "scripts"))

from harness import PerfConfig, bucket_percentile, deterministic_session, http_route_deltas, latest_migration, pool_delta
from report import build_report, human_summary
from seed import ACCOUNT_COUNT, COMPANIES, EMPLOYEES, INDIVIDUALS, build_seed


def config_env(**overrides):
    values = {
        "PERF_DB_HOST": "127.0.0.1", "PERF_DB_PORT": "5432", "PERF_DB_USER": "perf",
        "PERF_DB_PASSWORD": "synthetic", "PERF_DB_NAME": "foodshop_perf_test",
        "PERF_ALLOW_RESET": "foodshop_perf_test", "PERF_STORAGE_ROOT": "/private/tmp/foodshop-perf-test",
    }
    values.update(overrides)
    return values


def metrics(acquires=0, duration=0, requests=0):
    return {
        "postgres_pool": {
            "max_conns": 10, "total_conns": 4, "acquired_conns": 2, "idle_conns": 2,
            "constructing_conns": 0, "acquire_count": acquires,
            "acquire_duration_nanoseconds": duration, "empty_acquire_count": 0,
            "canceled_acquire_count": 0, "new_conns_count": 4,
        },
        "go": {"goroutines": 12, "heap_alloc_bytes": 100, "heap_inuse_bytes": 200, "gc_cycles": 3},
        "http": {"routes": [{
            "method": "GET", "pattern": "/catalog/products", "requests": requests,
            "response_bytes": requests * 100, "duration_buckets": [
                {"upper_bound_nanoseconds": 5_000_000, "requests": requests // 2},
                {"upper_bound_nanoseconds": 100_000_000, "requests": requests},
                {"upper_bound_nanoseconds": None, "requests": requests},
            ],
        }]},
    }


class GuardTests(unittest.TestCase):
    def test_accepts_only_explicit_loopback_performance_target(self):
        PerfConfig.from_env(config_env()).assert_destructive_reset_safe()
        for change in (
            {"PERF_DB_HOST": "db.production.invalid"},
            {"PERF_DB_NAME": "foodshop"},
            {"PERF_ALLOW_RESET": "other"},
            {"PERF_STORAGE_ROOT": "/Users/ood/MyProjects/foodshop"},
        ):
            with self.subTest(change=change), self.assertRaises(ValueError):
                PerfConfig.from_env(config_env(**change)).assert_destructive_reset_safe()

    def test_latest_migration_is_069(self):
        self.assertEqual(latest_migration(), 69)


class SeedTests(unittest.TestCase):
    def test_seed_is_synthetic_and_complete(self):
        sql, sessions = build_seed()
        self.assertEqual(ACCOUNT_COUNT, 1000)
        self.assertEqual(INDIVIDUALS + COMPANIES + EMPLOYEES, ACCOUNT_COUNT)
        self.assertEqual(len(sessions), ACCOUNT_COUNT)
        self.assertIn("@foodshop.perf.invalid", sql)
        self.assertIn("DEV-VOL-000001", sql)
        self.assertIn("perf-history-", sql)
        self.assertNotIn("@gmail.", sql)

    def test_seeded_session_tokens_match_database_hashes(self):
        first = deterministic_session(1)
        repeated = deterministic_session(1)
        other = deterministic_session(2)
        self.assertEqual(first, repeated)
        self.assertNotEqual(first["session"], other["session"])
        self.assertEqual(len(bytes.fromhex(first["session_hash"])), 32)
        self.assertEqual(len(first["session"]), 43)


class MetricsTests(unittest.TestCase):
    def test_pool_deltas_and_mean(self):
        result = pool_delta(metrics(10, 1000, 10), metrics(14, 2200, 14))
        self.assertEqual(result["delta_acquire_count"], 4)
        self.assertEqual(result["mean_acquire_duration_nanoseconds"], 300)

    def test_counter_reset_is_rejected(self):
        with self.assertRaises(ValueError):
            pool_delta(metrics(10, 1000), metrics(9, 2200))

    def test_bucket_percentiles_are_bounded_estimates(self):
        buckets = metrics(requests=10)["http"]["routes"][0]["duration_buckets"]
        self.assertEqual(bucket_percentile(buckets, 0.5), 5_000_000)
        self.assertEqual(bucket_percentile(buckets, 0.99), 100_000_000)

    def test_http_route_delta(self):
        result = http_route_deltas(metrics(requests=2), metrics(requests=7))
        self.assertEqual(result[0]["requests"], 5)
        self.assertEqual(result[0]["response_bytes"], 500)
        self.assertEqual(result[0]["server_bucket_p50_ns"], 100_000_000)


class ReportTests(unittest.TestCase):
    def test_machine_and_human_report(self):
        before = {"foodshop": metrics(10, 1000, 2), "process": {"cpu_percent": 1.0, "rss_kib": 100, "open_fds": 8},
                  "postgres": {"total": 2, "active": 1, "idle": 1, "idle_in_transaction": 0, "waiting": 0}}
        after_metrics = metrics(14, 2200, 7)
        after_metrics["go"]["gc_cycles"] = 5
        after = {"foodshop": after_metrics, "process": {"cpu_percent": 4.0, "rss_kib": 130, "open_fds": 10},
                 "postgres": {"total": 4, "active": 2, "idle": 2, "idle_in_transaction": 0, "waiting": 0}}
        report = build_report([before, after], "catalog", 1, "5s")
        self.assertEqual(report["metadata"]["max_conns_effective"], 10)
        self.assertEqual(report["runtime"]["gc_cycles_delta"], 2)
        self.assertIn("not a capacity claim", report["interpretation"])
        self.assertIn("ne constitue pas", human_summary(report))


class K6ContractTests(unittest.TestCase):
    def test_scenarios_cover_auth_images_and_csrf(self):
        files = {path.name: path.read_text(encoding="utf-8") for path in (PERF_ROOT / "k6").glob("*.js")}
        self.assertEqual(set(files), {"lib.js", "idle.js", "catalog.js", "images.js", "images-direct.js", "orders-read.js", "checkout-distinct.js", "checkout-hot.js"})
        self.assertIn("If-None-Match", files["images.js"])
        self.assertIn("304", files["images.js"])
        direct = files["images-direct.js"]
        self.assertIn("dataset.distinct_product_ids", direct)
        self.assertIn("dataset.custom_image_count < 4", direct)
        self.assertIn("slice(0, 4)", direct)
        self.assertIn("directImageProductIDs.length !== 4", direct)
        self.assertEqual(direct.count("http.get("), 1)
        self.assertIn("for (const productID of directImageProductIDs)", direct)
        self.assertNotIn("/catalog/products?page", direct)
        self.assertNotIn("If-None-Match", direct)
        self.assertIn("params.tags.route = 'image-direct'", direct)
        self.assertIn("expect(response, 200", direct)
        self.assertIn("candidate.headers['Content-Type'] === 'image/png'", direct)
        self.assertIn("think();", direct)
        self.assertIn("Idempotency-Key", files["checkout-distinct.js"])
        self.assertIn("X-CSRF-Token", files["lib.js"])
        self.assertIn("PERF_ALLOW_HEAVY", files["lib.js"])


if __name__ == "__main__":
    unittest.main()
