#!/usr/bin/env python3
"""Seed deterministic synthetic identities, sessions, history and image fixtures."""

from __future__ import annotations

import base64
import collections
import pathlib

from harness import PerfConfig, deterministic_session, run, write_json

BASE_ACCOUNT_COUNT = 1000
BASE_INDIVIDUALS = 700
ADDITIONAL_INDIVIDUALS = 300
ACCOUNT_COUNT = BASE_ACCOUNT_COUNT + ADDITIONAL_INDIVIDUALS
INDIVIDUALS = BASE_INDIVIDUALS + ADDITIONAL_INDIVIDUALS
COMPANIES = 200
EMPLOYEES = 100
HISTORICAL_ORDERS = 300
CUSTOM_IMAGES = 24
SYNTHETIC_PASSWORD = "FoodShop-Perf-Only-2026!"
SYNTHETIC_PASSWORD_HASH = "$argon2id$v=19$m=19456,t=2,p=1$68/vJCLwjOO6NIgrcdwrcA$C9HPinQcnu3Ylie5oNc2UkE9i1ey6t/1OsLyePwLo4I"
PNG_1X1 = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")


def quote(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"


def validate_sessions(sessions: list[dict[str, str]]) -> None:
    expected = {"individual": INDIVIDUALS, "company": COMPANIES, "employee": EMPLOYEES}
    actual = collections.Counter(session["kind"] for session in sessions)
    if actual != expected:
        raise ValueError(f"invalid synthetic identity distribution: {dict(actual)}")
    for field in ("index", "email", "session", "csrf"):
        values = [session[field] for session in sessions]
        if len(set(values)) != ACCOUNT_COUNT:
            raise ValueError(f"synthetic sessions contain duplicate {field} values")


def build_seed() -> tuple[str, list[dict[str, str]]]:
    users = []
    sessions = []
    statements = ["BEGIN;", "SET LOCAL lock_timeout = '10s';"]
    for index in range(1, ACCOUNT_COUNT + 1):
        if index <= BASE_INDIVIDUALS or index > BASE_ACCOUNT_COUNT:
            role, customer, kind = "USER", "INDIVIDUAL", "individual"
        elif index <= BASE_INDIVIDUALS + COMPANIES:
            role, customer, kind = "USER", "COMPANY", "company"
        else:
            role, customer, kind = "EMPLOYEE", "INDIVIDUAL", "employee"
        email = f"perf-{kind}-{index:04d}@foodshop.perf.invalid"
        address = "'Rue Performance 1','1000','Lausanne','CH'" if kind == "individual" else "NULL,NULL,NULL,NULL"
        statements.append(
            "INSERT INTO users(customer_number,email,password_hash,first_name,last_name,customer_type,role,address,postal_code,locality,country,active) "
            f"VALUES('PERF-{index:04d}',{quote(email)},{quote(SYNTHETIC_PASSWORD_HASH)},'Synthetic',{quote(kind.title() + ' ' + str(index))},"
            f"'{customer}','{role}',{address},TRUE);"
        )
        session = deterministic_session(index)
        sessions.append({"index": index, "kind": kind, "email": email, "session": session["session"], "csrf": session["csrf"]})
        users.append((index, kind, email, session))

    statements.append("""
INSERT INTO companies(company_name,address,postal_code,locality,country,email,active,main_account_user_id)
SELECT 'Synthetic Company ' || substring(u.customer_number from 6),
       'Rue Performance 2','1000','Lausanne','CH',
       'company-' || substring(u.customer_number from 6) || '@foodshop.perf.invalid',TRUE,u.id
FROM users u WHERE u.email LIKE 'perf-company-%@foodshop.perf.invalid';

INSERT INTO company_employee_permissions(company_id,employee_user_id,active)
SELECT c.id,e.id,TRUE
FROM users e
JOIN LATERAL (
  SELECT id FROM companies ORDER BY id OFFSET ((substring(e.email from '[0-9]{4}')::int - 1) % 200) LIMIT 1
) c ON TRUE
WHERE e.email LIKE 'perf-employee-%@foodshop.perf.invalid';
""")
    for index, _, email, session in users:
        statements.append(
            "INSERT INTO sessions(token_hash,user_id,csrf_token_hash,created_at,last_seen_at,expires_at) "
            f"SELECT decode('{session['session_hash']}','hex'),id,decode('{session['csrf_hash']}','hex'),NOW(),NOW(),NOW()+INTERVAL '24 hours' "
            f"FROM users WHERE email={quote(email)};"
        )

    statements.append("""
UPDATE stocks SET quantity=1000000.000
WHERE product_id IN (SELECT id FROM products WHERE reference IN ('DEV-VOL-000001','DEV-VOL-000002','DEV-VOL-000003'));

UPDATE products SET image_path='products/' || id || '/perf.png'
WHERE id IN (SELECT id FROM products WHERE reference LIKE 'DEV-VOL-%' ORDER BY id LIMIT 24);

WITH synthetic_customers AS (
  SELECT id,customer_number,email,ROW_NUMBER() OVER (ORDER BY id) AS n
  FROM users WHERE email LIKE 'perf-individual-%@foodshop.perf.invalid' ORDER BY id LIMIT 300
), products_for_orders AS (
  SELECT p.id,p.reference,p.name,p.detail,p.origin,p.unit,p.price_cents,p.weight_kg,t.rate,
         ROW_NUMBER() OVER (ORDER BY p.reference) AS n
  FROM products p
  JOIN tax_categories t ON t.id=p.tax_category_id
  WHERE p.reference LIKE 'DEV-VOL-%'
  ORDER BY p.reference LIMIT 300
), order_seed AS (
  SELECT c.*,p.id AS product_id,p.reference,p.name,p.detail,p.origin,p.unit,p.price_cents,p.weight_kg,p.rate,
         CASE WHEN p.reference='DEV-VOL-000001' THEN 2 ELSE 1+((c.n-1)%3) END::numeric AS quantity,
         (CASE WHEN p.reference='DEV-VOL-000001' THEN 2 ELSE 1+((c.n-1)%3) END
          * CASE WHEN p.unit='KG' THEN p.weight_kg ELSE 1 END
          * p.price_cents)::numeric AS line_ht_exact_cents,
         'perf-history-'||c.n AS seed_key
  FROM synthetic_customers c JOIN products_for_orders p USING(n)
), inserted_orders AS (
  INSERT INTO orders(
    order_number,customer_user_id,created_by_user_id,status,payment_mode,payment_status,
    planned_delivery_date,customer_number,customer_name,customer_email,customer_phone,
    delivery_address,delivery_postal_code,delivery_locality,delivery_country,
    idempotency_key,idempotency_request_hash,total_ht_exact_cents,total_ht_cents,total_vat_cents,
    total_ttc_cents,total_ht_rounding_policy,total_ttc_rounding_policy,cash_rounding_cents,created_at,updated_at,customer_type)
  SELECT 'FS-20260916-' || LPAD(n::text,6,'0'),id,id,'DELIVERED','INVOICE','PENDING',
         CURRENT_DATE-1,customer_number,'Synthetic Customer '||n,email,NULL,
         'Rue Performance 1','1000','Lausanne','CH',seed_key,
         decode(LPAD(to_hex(n),64,'0'),'hex'),line_ht_exact_cents,ROUND(line_ht_exact_cents,0),
         ROUND(line_ht_exact_cents*rate/100,0),
         ROUND(line_ht_exact_cents,0)+ROUND(line_ht_exact_cents*rate/100,0),'CENT','CENT',0,
         NOW()-(n||' minutes')::interval,NOW()-(n||' minutes')::interval,'INDIVIDUAL'
  FROM order_seed RETURNING id,customer_user_id,created_at,idempotency_key
)
INSERT INTO order_items(order_id,product_id,product_reference,product_name,product_detail,product_origin,
                        quantity,unit_price_cents,line_total_cents,product_unit,vat_rate,line_ht_exact_cents,
                        pricing_model,package_weight_kg,created_at)
SELECT o.id,s.product_id,s.reference,s.name,s.detail,s.origin,s.quantity,s.price_cents,
       ROUND(s.line_ht_exact_cents,0),s.unit,s.rate,s.line_ht_exact_cents,'PACKAGE_V2',
       CASE WHEN s.unit='KG' THEN s.weight_kg ELSE NULL END,o.created_at
FROM inserted_orders o JOIN order_seed s ON s.seed_key=o.idempotency_key;

INSERT INTO order_events(order_id,event_type,created_by_user_id,created_at)
SELECT id,'CREATED',customer_user_id,created_at FROM orders WHERE idempotency_key LIKE 'perf-history-%';
INSERT INTO order_events(order_id,event_type,created_by_user_id,created_at)
SELECT id,'DELIVERED',customer_user_id,created_at+INTERVAL '30 seconds' FROM orders WHERE idempotency_key LIKE 'perf-history-%';

DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM products
    WHERE reference LIKE 'DEV-VOL-%' AND unit NOT IN ('PIECE','COLIS','BOUTEILLE','KG')
  ) THEN RAISE EXCEPTION 'performance seed contains a non-modern product unit'; END IF;
  IF EXISTS (
    SELECT 1 FROM products
    WHERE reference LIKE 'DEV-VOL-%' AND unit='KG' AND (weight_kg IS NULL OR weight_kg<=0)
  ) THEN RAISE EXCEPTION 'performance seed contains KG without package weight'; END IF;
  IF EXISTS (
    SELECT 1 FROM order_items item JOIN orders o ON o.id=item.order_id
    WHERE o.idempotency_key LIKE 'perf-history-%' AND (
      item.pricing_model<>'PACKAGE_V2' OR item.quantity<=0 OR item.quantity<>TRUNC(item.quantity)
      OR (item.product_unit='KG' AND (item.package_weight_kg IS NULL OR item.package_weight_kg<=0))
      OR (item.product_unit IN ('PIECE','COLIS','BOUTEILLE') AND item.package_weight_kg IS NOT NULL)
      OR item.line_ht_exact_cents<>item.quantity*COALESCE(item.package_weight_kg,1)*item.unit_price_cents
      OR item.line_total_cents<>ROUND(item.line_ht_exact_cents,0)
    )
  ) THEN RAISE EXCEPTION 'performance seed contains an invalid PACKAGE_V2 snapshot'; END IF;
  IF EXISTS (
    SELECT 1
    FROM orders o
    JOIN order_items item ON item.order_id=o.id
    WHERE o.idempotency_key LIKE 'perf-history-%' AND (
      o.total_ht_exact_cents<>item.line_ht_exact_cents
      OR o.total_ht_cents<>ROUND(item.line_ht_exact_cents,0)
      OR o.total_vat_cents<>ROUND(item.line_ht_exact_cents*item.vat_rate/100,0)
      OR o.total_ttc_cents<>ROUND(item.line_ht_exact_cents,0)
        +ROUND(item.line_ht_exact_cents*item.vat_rate/100,0)
    )
  ) THEN RAISE EXCEPTION 'performance seed contains inconsistent Order totals'; END IF;
  IF NOT EXISTS (
    SELECT 1 FROM order_items item JOIN products p ON p.id=item.product_id
    WHERE p.reference='DEV-VOL-000001' AND item.pricing_model='PACKAGE_V2'
      AND item.product_unit='KG' AND item.quantity=2 AND item.package_weight_kg=1.500
      AND item.unit_price_cents=3500 AND item.line_ht_exact_cents=10500.000
  ) THEN RAISE EXCEPTION 'performance seed reference KG snapshot is missing'; END IF;
END $$;
COMMIT;
""")
    return "\n".join(statements), sessions


def main() -> int:
    config = PerfConfig.from_env()
    config.assert_destructive_reset_safe()
    sql, sessions = build_seed()
    validate_sessions(sessions)
    run(config.psql_args(), env=config.db_env(), input_text=sql)

    result = run(config.psql_args() + ["-At", "-c", "SELECT id FROM products WHERE image_path IS NOT NULL ORDER BY id"],
                 env=config.db_env(), capture=True)
    for product_id in result.stdout.splitlines():
        destination = config.storage_root / "products" / product_id / "perf.png"
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(PNG_1X1)

    write_json(config.session_file, {
        "synthetic_password": SYNTHETIC_PASSWORD,
        "distribution": {"individual": INDIVIDUALS, "company": COMPANIES, "employee": EMPLOYEES},
        "sessions": sessions,
    })
    config.session_file.chmod(0o600)
    products = run(
        config.psql_args() + ["-At", "-F", ":", "-c",
                              "SELECT reference,id FROM products WHERE reference LIKE 'DEV-VOL-%' ORDER BY reference LIMIT 101"],
        env=config.db_env(), capture=True,
    ).stdout.splitlines()
    product_ids = {reference: identifier for reference, identifier in (line.split(":", 1) for line in products)}
    dataset_file = config.session_file.with_name("dataset.json")
    write_json(dataset_file, {
        "hot_product_id": product_ids["DEV-VOL-000001"],
        "distinct_product_ids": [product_ids[f"DEV-VOL-{index:06d}"] for index in range(2, 102)],
        "custom_image_count": CUSTOM_IMAGES,
        "historical_order_count": HISTORICAL_ORDERS,
    })
    dataset_file.chmod(0o600)
    print(f"seeded {ACCOUNT_COUNT} synthetic accounts, {HISTORICAL_ORDERS} orders, 1200 products, {CUSTOM_IMAGES} custom images")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
