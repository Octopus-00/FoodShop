import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest import mock


SCRIPT = Path(__file__).resolve().parents[1] / "order-customer-type-backfill.py"
SPEC = importlib.util.spec_from_file_location("order_customer_type_backfill", SCRIPT)
BACKFILL = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BACKFILL)


class OrderCustomerTypeBackfillTest(unittest.TestCase):
    def test_manifest_is_sealed_and_has_exact_historical_decisions(self):
        rows = BACKFILL.approved_rows()
        self.assertEqual(len(rows), 11)
        self.assertEqual(sum(row["expected_customer_type"] == "COMPANY" for row in rows), 5)
        self.assertIn("ORIGINAL_ITEMS_RECONSTRUCTED", next(row for row in rows if row["order_id"] == 41469)["evidence_codes"])

    def test_tampered_manifest_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            manifest = Path(directory) / BACKFILL.MANIFEST.name
            seal = Path(str(manifest) + ".sha256")
            manifest.write_bytes(BACKFILL.MANIFEST.read_bytes() + b" ")
            seal.write_bytes(BACKFILL.SEAL.read_bytes())
            with mock.patch.object(BACKFILL, "MANIFEST", manifest), mock.patch.object(BACKFILL, "SEAL", seal):
                with self.assertRaisesRegex(ValueError, "SHA-256 mismatch"):
                    BACKFILL.approved_rows()

    def test_unexpected_untyped_order_is_rejected(self):
        rows = BACKFILL.approved_rows()
        actual = [
            [str(row["order_id"]), "1" if row["company_id_present"] else "0", row["payment_mode"],
             "1", "1", str(row["order_item_count"]), "<NULL>"]
            for row in rows
        ]
        actual.append(["999999", "0", "DELIVERY", "1", "1", "1", "<NULL>"])
        with mock.patch.object(BACKFILL, "query", side_effect=[
            [["073_add_order_customer_type"]], [["1"]], actual,
        ]):
            with self.assertRaisesRegex(ValueError, "unexpected historical or untyped order 999999"):
                BACKFILL.validate(rows, "temporary_clone", "before-backfill")

    def test_additional_typed_order_is_allowed_after_expand(self):
        rows = BACKFILL.approved_rows()
        actual = [
            [str(row["order_id"]), "1" if row["company_id_present"] else "0", row["payment_mode"],
             "1", "1", str(row["order_item_count"]), "<NULL>"]
            for row in rows
        ]
        actual.append(["999999", "0", "DELIVERY", "1", "1", "1", "INDIVIDUAL"])
        with mock.patch.object(BACKFILL, "query", side_effect=[
            [["073_add_order_customer_type"]], [["1"]], actual,
        ]):
            BACKFILL.validate(rows, "temporary_clone", "before-backfill")

    def test_emitted_sql_is_targeted_and_atomic(self):
        sql = BACKFILL.emit_sql(BACKFILL.approved_rows())
        for required in (
            "BEGIN;", "COMMIT;", "LOCK TABLE orders, order_items", "customer_type IS NULL",
            "affected <> 11", "m.order_id", "approved historical Order precondition mismatch",
        ):
            self.assertIn(required, sql)
        self.assertNotIn("CASE WHEN company_id", sql)


if __name__ == "__main__":
    unittest.main()
