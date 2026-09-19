import json
import os
import pathlib
import sys
import tempfile
import unittest
from collections import Counter

PERF_ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PERF_ROOT / "scripts"))

from harness import PerfConfig, bucket_percentile, deterministic_session, http_route_deltas, latest_migration, pool_delta
from report import build_report, human_summary
from seed import (
    ACCOUNT_COUNT, ADDITIONAL_INDIVIDUALS, BASE_ACCOUNT_COUNT, BASE_INDIVIDUALS,
    COMPANIES, EMPLOYEES, INDIVIDUALS, build_seed,
    validate_sessions,
)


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

    def test_latest_migration_is_074(self):
        self.assertEqual(latest_migration(), 74)


class SeedTests(unittest.TestCase):
    def test_seed_is_synthetic_and_complete(self):
        sql, sessions = build_seed()
        self.assertEqual(BASE_ACCOUNT_COUNT, 1000)
        self.assertEqual(BASE_INDIVIDUALS, 700)
        self.assertEqual(ADDITIONAL_INDIVIDUALS, 300)
        self.assertEqual(ACCOUNT_COUNT, 1300)
        self.assertEqual(INDIVIDUALS, 1000)
        self.assertEqual(INDIVIDUALS + COMPANIES + EMPLOYEES, ACCOUNT_COUNT)
        self.assertEqual(len(sessions), ACCOUNT_COUNT)
        self.assertEqual(Counter(session["kind"] for session in sessions), {
            "individual": 1000, "company": 200, "employee": 100,
        })
        self.assertIn("@foodshop.perf.invalid", sql)
        self.assertIn("DEV-VOL-000001", sql)
        self.assertIn("perf-history-", sql)
        self.assertNotIn("@gmail.", sql)

    def test_historical_orders_use_package_v2_snapshots(self):
        sql, _ = build_seed()
        self.assertIn("cash_rounding_cents,created_at,updated_at,customer_type)", sql)
        self.assertIn("NOW()-(n||' minutes')::interval,'INDIVIDUAL'", sql)
        self.assertIn("'PACKAGE_V2'", sql)
        self.assertIn("item.quantity<>TRUNC(item.quantity)", sql)
        self.assertIn("item.package_weight_kg IS NULL", sql)
        self.assertIn("item.package_weight_kg IS NOT NULL", sql)
        self.assertIn("item.quantity*COALESCE(item.package_weight_kg,1)*item.unit_price_cents", sql)
        self.assertIn("item.line_total_cents<>ROUND(item.line_ht_exact_cents,0)", sql)
        self.assertIn("o.total_ht_exact_cents<>item.line_ht_exact_cents", sql)
        self.assertIn("o.total_vat_cents<>ROUND(item.line_ht_exact_cents*item.vat_rate/100,0)", sql)

    def test_seed_keeps_reference_kg_package_pricing_case(self):
        sql, _ = build_seed()
        self.assertIn("p.reference='DEV-VOL-000001'", sql)
        self.assertIn("item.quantity=2", sql)
        self.assertIn("item.package_weight_kg=1.500", sql)
        self.assertIn("item.unit_price_cents=3500", sql)
        self.assertIn("item.line_ht_exact_cents=10500.000", sql)

    def test_seed_adds_individuals_without_replacing_existing_populations(self):
        _, sessions = build_seed()
        by_email = {session["email"]: session for session in sessions}
        self.assertEqual(by_email["perf-individual-0700@foodshop.perf.invalid"]["kind"], "individual")
        self.assertEqual(by_email["perf-company-0701@foodshop.perf.invalid"]["kind"], "company")
        self.assertEqual(by_email["perf-company-0900@foodshop.perf.invalid"]["kind"], "company")
        self.assertEqual(by_email["perf-employee-0901@foodshop.perf.invalid"]["kind"], "employee")
        self.assertEqual(by_email["perf-employee-1000@foodshop.perf.invalid"]["kind"], "employee")
        self.assertEqual(by_email["perf-individual-1001@foodshop.perf.invalid"]["kind"], "individual")
        self.assertEqual(by_email["perf-individual-1300@foodshop.perf.invalid"]["kind"], "individual")

    def test_seeded_identities_and_tokens_are_unique(self):
        _, sessions = build_seed()
        validate_sessions(sessions)
        individuals = [session for session in sessions if session["kind"] == "individual"]
        self.assertEqual(len(individuals), 1000)
        self.assertEqual(len({session["index"] for session in individuals}), 1000)
        self.assertEqual(len({session["email"] for session in individuals}), 1000)
        self.assertEqual(len({session["session"] for session in individuals}), 1000)
        self.assertEqual(len({session["csrf"] for session in individuals}), 1000)
        self.assertEqual(len({session["session"] for session in sessions}), 1300)

    def test_seed_validation_rejects_duplicate_sessions(self):
        _, sessions = build_seed()
        sessions[-1]["session"] = sessions[0]["session"]
        with self.assertRaisesRegex(ValueError, "duplicate session"):
            validate_sessions(sessions)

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
        self.assertIn("sessions.filter((entry) => entry.kind === 'individual')", files["lib.js"])
        self.assertIn("requested VU ${vu} exceeds ${candidates.length} ${kind} identities", files["lib.js"])
        self.assertIn("return identityForVU(kind, __VU)", files["lib.js"])
        self.assertNotIn("% range", files["lib.js"])


if __name__ == "__main__":
    unittest.main()
