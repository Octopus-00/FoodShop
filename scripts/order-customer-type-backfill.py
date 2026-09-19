#!/usr/bin/env python3
"""Validate the approved order-type manifest or emit its guarded backfill SQL.

Validation is read only. This program never executes the emitted mutation SQL.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys


ROOT = Path(__file__).resolve().parent.parent
MANIFEST = ROOT / "api/backfill/order_customer_type_073.json"
SEAL = Path(str(MANIFEST) + ".sha256")
PSQL = os.environ.get("FOODSHOP_PSQL", "psql")


def approved_rows():
    data = MANIFEST.read_bytes()
    seal = SEAL.read_text().strip().split()
    if len(seal) != 2 or seal[1] != MANIFEST.name or seal[0] != hashlib.sha256(data).hexdigest():
        raise ValueError("manifest SHA-256 mismatch")
    document = json.loads(data)
    if set(document) != {"format_version", "source_schema_version", "target_schema_version", "orders"}:
        raise ValueError("unexpected manifest fields")
    if document["format_version"] != 1 or document["source_schema_version"] != "072_add_promotion_minimum_quantity" or document["target_schema_version"] != "073_add_order_customer_type":
        raise ValueError("unexpected manifest version")
    rows = document["orders"]
    if len(rows) != 11 or [r["order_id"] for r in rows] != sorted({r["order_id"] for r in rows}):
        raise ValueError("expected exactly 11 distinct ascending order IDs")
    counts = {"INDIVIDUAL": 0, "COMPANY": 0}
    for row in rows:
        if set(row) != {"order_id", "expected_customer_type", "evidence_codes", "company_id_present", "payment_mode", "order_item_count"}:
            raise ValueError("unexpected row fields")
        kind = row["expected_customer_type"]
        if kind not in counts or type(row["order_id"]) is not int or row["order_id"] <= 0 or type(row["order_item_count"]) is not int or row["order_item_count"] <= 0:
            raise ValueError("invalid row value")
        company = kind == "COMPANY"
        evidence = ["COMPANY_FK_PRESENT"] if company else ["DELIVERY_RULE_HISTORICALLY_PROVEN"]
        if row["order_id"] == 41469:
            evidence.append("ORIGINAL_ITEMS_RECONSTRUCTED")
        if row["company_id_present"] is not company or row["payment_mode"] != ("INVOICE" if company else "DELIVERY") or row["evidence_codes"] != evidence:
            raise ValueError("inconsistent approved evidence")
        counts[kind] += 1
    if counts != {"INDIVIDUAL": 6, "COMPANY": 5}:
        raise ValueError("expected six Individual and five Company orders")
    return rows


def query(database, sql):
    environment = os.environ.copy()
    environment["PGOPTIONS"] = (environment.get("PGOPTIONS", "") + " -c default_transaction_read_only=on").strip()
    process = subprocess.run(
        [PSQL, "-X", "-A", "-t", "-F", "|", "-v", "ON_ERROR_STOP=1", "-d", database, "-c", sql],
        env=environment, text=True, capture_output=True, check=False,
    )
    if process.returncode:
        raise ValueError(f"read-only PostgreSQL query failed (exit {process.returncode})")
    return [line.split("|") for line in process.stdout.splitlines() if line]


def validate(rows, database, phase):
    version = query(database, "SELECT max(version) FROM schema_migrations")
    expected_version = "072_add_promotion_minimum_quantity" if phase == "before-073" else "073_add_order_customer_type"
    if version != [[expected_version]]:
        raise ValueError(f"unexpected terminal migration for {phase}")
    column = query(database, "SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='orders' AND column_name='customer_type'")
    if column != [["0" if phase == "before-073" else "1"]]:
        raise ValueError("unexpected orders.customer_type column state")
    type_column = "'<ABSENT>'" if phase == "before-073" else "coalesce(o.customer_type::text, '<NULL>')"
    actual = query(database, f"""SELECT o.id, (o.company_id IS NOT NULL)::int, o.payment_mode::text,
        (o.idempotency_key IS NOT NULL)::int, (o.idempotency_request_hash IS NOT NULL)::int,
        (SELECT count(*) FROM order_items i WHERE i.order_id=o.id), {type_column}
        FROM orders o ORDER BY o.id""")
    approved = {r["order_id"]: r for r in rows}
    observed = {}
    for values in actual:
        if len(values) != 7:
            raise ValueError("unexpected Order projection")
        order_id = int(values[0])
        observed[order_id] = values
        if order_id not in approved:
            if phase == "before-073" or values[6] in ("<NULL>", "<ABSENT>") or values[6] not in ("INDIVIDUAL", "COMPANY"):
                raise ValueError(f"unexpected historical or untyped order {order_id}")
            continue  # New, explicitly typed post-073 order.
        row = approved[order_id]
        expected_type = "<ABSENT>" if phase == "before-073" else ("<NULL>" if phase == "before-backfill" else row["expected_customer_type"])
        if values[1:] != ["1" if row["company_id_present"] else "0", row["payment_mode"], "1", "1", str(row["order_item_count"]), expected_type]:
            raise ValueError(f"manifest precondition failed for order {order_id}")
    if set(approved) - set(observed):
        raise ValueError("approved historical order missing")
    if phase == "after-backfill" and any(values[6] == "<NULL>" for values in actual):
        raise ValueError("untyped Order remains")
    print(f"PASS {phase}: {len(approved)} approved historical orders; {len(actual) - len(approved)} additional typed orders; manifest SHA-256 verified")


def emit_sql(rows):
    values = ",\n".join(
        f"    ({r['order_id']}, '{r['expected_customer_type']}', {'TRUE' if r['company_id_present'] else 'FALSE'}, '{r['payment_mode']}', {r['order_item_count']})"
        for r in rows
    )
    seal = SEAL.read_text().split()[0]
    return f"""-- Generated from approved manifest SHA-256 {seal}. Review target database before execution.
\\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';
LOCK TABLE orders, order_items IN SHARE ROW EXCLUSIVE MODE;
CREATE TEMP TABLE approved_order_customer_type (
    order_id bigint PRIMARY KEY,
    expected_customer_type customer_type NOT NULL,
    company_id_present boolean NOT NULL,
    payment_mode payment_mode NOT NULL,
    order_item_count integer NOT NULL
) ON COMMIT DROP;
INSERT INTO approved_order_customer_type VALUES
{values};
DO $$
DECLARE affected integer;
BEGIN
    IF (SELECT count(*) FROM approved_order_customer_type) <> 11 THEN
        RAISE EXCEPTION 'manifest row count mismatch';
    END IF;
    IF EXISTS (SELECT id FROM orders WHERE customer_type IS NULL
               EXCEPT SELECT order_id FROM approved_order_customer_type) THEN
        RAISE EXCEPTION 'unapproved untyped Order exists';
    END IF;
    IF EXISTS (
        SELECT 1 FROM approved_order_customer_type m LEFT JOIN orders o ON o.id=m.order_id
        WHERE o.id IS NULL OR o.customer_type IS NOT NULL
           OR (o.company_id IS NOT NULL) <> m.company_id_present
           OR o.payment_mode <> m.payment_mode
           OR o.idempotency_key IS NULL OR o.idempotency_request_hash IS NULL
           OR (SELECT count(*) FROM order_items i WHERE i.order_id=m.order_id) <> m.order_item_count
    ) THEN
        RAISE EXCEPTION 'approved historical Order precondition mismatch';
    END IF;
    UPDATE orders o SET customer_type=m.expected_customer_type
    FROM approved_order_customer_type m
    WHERE o.id=m.order_id AND o.customer_type IS NULL
      AND (o.company_id IS NOT NULL)=m.company_id_present
      AND o.payment_mode=m.payment_mode
      AND o.idempotency_key IS NOT NULL AND o.idempotency_request_hash IS NOT NULL
      AND (SELECT count(*) FROM order_items i WHERE i.order_id=m.order_id)=m.order_item_count;
    GET DIAGNOSTICS affected = ROW_COUNT;
    IF affected <> 11 THEN
        RAISE EXCEPTION 'backfill affected %, expected 11', affected;
    END IF;
    IF EXISTS (
        SELECT 1 FROM approved_order_customer_type m JOIN orders o ON o.id=m.order_id
        WHERE o.customer_type <> m.expected_customer_type
    ) OR EXISTS (SELECT 1 FROM orders WHERE customer_type IS NULL)
      OR EXISTS (SELECT 1 FROM orders WHERE customer_type='INDIVIDUAL' AND company_id IS NOT NULL) THEN
        RAISE EXCEPTION 'backfill postcondition mismatch';
    END IF;
END $$;
COMMIT;
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--validate", choices=["before-073", "before-backfill", "after-backfill"])
    group.add_argument("--emit-sql", action="store_true")
    parser.add_argument("--expect-db", help="Exact target DB name, required for validation")
    args = parser.parse_args()
    try:
        rows = approved_rows()
        if args.emit_sql:
            sys.stdout.write(emit_sql(rows))
        else:
            if not args.expect_db:
                parser.error("--expect-db is required with --validate")
            validate(rows, args.expect_db, args.validate)
    except (ValueError, OSError, json.JSONDecodeError) as error:
        print(f"FAIL: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
