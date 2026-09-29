-- Run as a PostgreSQL administrator. Passwords are intentionally absent and
-- must be injected through the production secret-management procedure.
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'foodshop') THEN
    CREATE ROLE foodshop LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'foodshop_backup') THEN
    CREATE ROLE foodshop_backup LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'foodshop_restore_test') THEN
    CREATE ROLE foodshop_restore_test LOGIN NOSUPERUSER CREATEDB NOCREATEROLE NOINHERIT;
  END IF;
END $$;

ALTER ROLE foodshop NOSUPERUSER NOCREATEDB NOCREATEROLE INHERIT;
ALTER ROLE foodshop_backup NOSUPERUSER NOCREATEDB NOCREATEROLE INHERIT;
ALTER ROLE foodshop_restore_test NOSUPERUSER CREATEDB NOCREATEROLE NOINHERIT;

GRANT CONNECT ON DATABASE foodshop TO foodshop_backup;
GRANT pg_read_all_data TO foodshop_backup;

-- On a freshly reconstructed cluster, the administrator must create the
-- database owned by foodshop (CREATE DATABASE foodshop OWNER foodshop) before
-- restoring/applying migrations. This file deliberately does not change the
-- owner of an existing production database.

-- pg_read_all_data grants read access to all tables, views and sequences plus
-- schema USAGE in databases the role can connect to. It does not bypass
-- row-level security and grants no writes. Review CONNECT privileges on every
-- database in the cluster so this account cannot read unrelated databases.
-- foodshop_restore_test is deliberately separate because CREATEDB must never
-- be added to the read-only backup identity.
