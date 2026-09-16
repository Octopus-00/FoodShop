#!/usr/bin/env python3
"""Drop, recreate, migrate and seed the explicitly opted-in performance database."""

from __future__ import annotations

import pathlib
import shutil
import sys

from harness import PerfConfig, ROOT, latest_migration, run


def main() -> int:
    config = PerfConfig.from_env()
    config.assert_destructive_reset_safe()
    env = config.db_env()

    # Database identifiers cannot be parameters; the strict guard above makes
    # this quoted interpolation safe and intentionally narrow.
    database = config.db_name.replace('"', '""')
    sql = f'''SELECT pg_terminate_backend(pid) FROM pg_stat_activity
WHERE datname = '{database}' AND pid <> pg_backend_pid();
DROP DATABASE IF EXISTS "{database}";
CREATE DATABASE "{database}";
'''
    run(config.psql_args(config.db_admin_db), env=env, input_text=sql)

    storage = config.storage_root.expanduser().resolve()
    if storage.exists():
        shutil.rmtree(storage)
    storage.mkdir(parents=True, mode=0o750)

    run(["go", "run", "./cmd/migration-check"], cwd=ROOT / "api", env=env)
    run(["go", "run", "./cmd/dev-seed-catalog-volume"], cwd=ROOT / "api",
        env={**env, "FOODSHOP_ALLOW_DEV_SEED": "1"})
    run([sys.executable, str(pathlib.Path(__file__).with_name("seed.py"))], env=env)
    print(f"performance database reset: {config.db_name}, migrations 001-{latest_migration():03d}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
