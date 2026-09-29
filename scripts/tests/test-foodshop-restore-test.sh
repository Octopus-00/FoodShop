#!/bin/sh

set -eu
umask 077

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
SCRIPTS_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && /bin/pwd -P)
RESTORE_SCRIPT="$SCRIPTS_DIR/test-foodshop-restore.sh"
STORAGE_SCRIPT="$SCRIPTS_DIR/backup-storage.sh"
WORK=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-restore-synthetic.XXXXXX")
TOOLS="$WORK/tools"
PGDATA="$WORK/pgdata"
SET_ID="foodshop-$(/bin/date '+%Y%m%d-%H%M%S')"
/bin/mkdir -p "$TOOLS" "$PGDATA"

cleanup() {
  status=$?
  /bin/rm -rf -- "$WORK"
  exit "$status"
}
trap cleanup 0

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

expect_failure() {
  if "$@" >/dev/null 2>&1; then
    fail "command unexpectedly succeeded: $*"
  fi
}

cat >"$TOOLS/pg_restore" <<'SH'
#!/bin/sh
set -eu
scenario=${FAKE_SCENARIO:-success}
case ${1:-} in
  --version) echo 'pg_restore (PostgreSQL) 17.11'; exit 0 ;;
  --list)
    /usr/bin/grep -q '^INVALID' "$2" 2>/dev/null && exit 1
    cat <<'EOF'
1; 0 0 TABLE public invoices test
2; 0 0 TABLE public order_items test
3; 0 0 TABLE public orders test
4; 0 0 TABLE public products test
5; 0 0 TABLE public schema_migrations test
6; 0 0 TABLE public users test
7; 0 0 SEQUENCE public orders_id_seq test
8; 0 0 TABLE DATA public invoices test
9; 0 0 TABLE DATA public order_items test
10; 0 0 TABLE DATA public orders test
11; 0 0 TABLE DATA public products test
12; 0 0 TABLE DATA public schema_migrations test
13; 0 0 TABLE DATA public users test
EOF
    exit 0
    ;;
esac

schema=0
table=
output=
for argument in "$@"; do
  case $argument in
    --schema-only) schema=1 ;;
    --table=*) table=${argument#--table=} ;;
    --file=*) output=${argument#--file=} ;;
  esac
done
if [ "$schema" -eq 1 ]; then
  cat >"$output" <<'EOF'
CREATE TABLE public.products (id bigint);
CREATE TABLE public.users (id bigint);
CREATE TABLE public.orders (id bigint);
CREATE TABLE public.order_items (id bigint);
CREATE TABLE public.invoices (id bigint);
CREATE TABLE public.schema_migrations (version text);
CREATE SEQUENCE public.orders_id_seq;
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT chk_test CHECK (id > 0) NOT VALID;
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT fk_test FOREIGN KEY (id) REFERENCES public.users(id);
EOF
  exit 0
fi
if [ -n "$table" ]; then
  case $table in
    products) count=3 ;;
    users) count=2 ;;
    orders) count=2 ;;
    order_items) count=2 ;;
    invoices) count=1 ;;
    schema_migrations) count=2 ;;
    *) exit 1 ;;
  esac
  echo "COPY public.$table (value) FROM stdin;"
  index=1
  while [ "$index" -le "$count" ]; do
    if [ "$table" = schema_migrations ]; then
      [ "$index" -eq 1 ] && echo '071_previous' || echo '072_add_promotion_minimum_quantity'
    else
      echo "$index"
    fi
    index=$((index + 1))
  done
  echo '\.'
  exit 0
fi
[ "$scenario" != restore_fail ] || exit 1
: >"${FAKE_MARKERS:?}/restored"
SH

cat >"$TOOLS/psql" <<'SH'
#!/bin/sh
set -eu
scenario=${FAKE_SCENARIO:-success}
sql=
file=
field_separator=
null_setting=
for argument in "$@"; do
  case $argument in
    --command=*) sql=${argument#--command=} ;;
    --file=*) file=${argument#--file=} ;;
    --field-separator=*) field_separator=${argument#--field-separator=} ;;
    --pset=null=*) null_setting=${argument#--pset=null=} ;;
  esac
done
if [ -n "$file" ]; then
  [ "$scenario" != sequence_inconsistent ]
  exit
fi
[ "$field_separator" = "$(printf '\t')" ] || exit 1
[ "$null_setting" = '\N' ] || exit 1
case $sql in
  *foodshop:server-version*) echo 170000 ;;
  *foodshop:data-directory*) echo "${FAKE_PGDATA:?}" ;;
  *foodshop:database-exists*) [ "$scenario" = collision ] && echo 1 || true ;;
  *foodshop:migrations*) [ "$scenario" = migration_mismatch ] && echo '1|071_previous' || echo '2|072_add_promotion_minimum_quantity' ;;
  *foodshop:tables*)
    printf '%s\n' invoices order_items orders products schema_migrations users
    [ "$scenario" != tables_mismatch ] || echo unexpected
    ;;
  *foodshop:counts*)
    printf '%s\n' products=3 users=2 orders=2 order_items=2 invoices=1
    [ "$scenario" = count_mismatch ] && echo schema_migrations=3 || echo schema_migrations=2
    ;;
  *foodshop:not-valid*) [ "$scenario" = not_valid_mismatch ] && true || echo 'orders.chk_test' ;;
  *foodshop:foreign-keys*) echo '1|0' ;;
  *foodshop:invalid-indexes*) [ "$scenario" = invalid_index ] && echo bad_index || true ;;
  *foodshop:sequences*) echo orders_id_seq ;;
  *foodshop:extensions*) echo plpgsql ;;
  *foodshop:storage-references*)
    pdf_sha=$(/usr/bin/shasum -a 256 "${FAKE_STORAGE_SOURCE:?}/invoices/facture.pdf" | /usr/bin/awk '{print $1}')
    logo_sha=$(/usr/bin/shasum -a 256 "$FAKE_STORAGE_SOURCE/seller/logo.png" | /usr/bin/awk '{print $1}')
    [ "$scenario" = db_sha_mismatch ] && logo_sha=0000000000000000000000000000000000000000000000000000000000000000
    if [ "$scenario" = legacy_pipe_output ]; then
      printf 'product|products/répertoire espace/été|東京.png|\n'
    elif [ "$scenario" = malformed_row ]; then
      printf 'product\tproducts/répertoire espace/été|東京.png\t\textra\n'
    elif [ "$scenario" = unknown_type ]; then
      printf 'unknown\tproducts/répertoire espace/été|東京.png\t\n'
    else
      printf 'product\tproducts/répertoire espace/été|東京.png\t\n'
      printf 'invoice_pdf\tinvoices/facture.pdf\t%s\n' "$pdf_sha"
      [ "$scenario" = null_digest ] && logo_sha='\N'
      printf 'seller_logo\tseller/logo.png\t%s\n' "$logo_sha"
      [ "$scenario" != db_ref_missing ] || printf 'product\tproducts/absent.png\t\n'
    fi
    ;;
  *foodshop:outbox-counts*) echo '1|1' ;;
  *foodshop:outbox*) [ "$scenario" != orphan ] && echo 'pending/à supprimer.bin' || true ;;
  *) echo "unexpected fake psql query" >&2; exit 1 ;;
esac
SH

cat >"$TOOLS/createdb" <<'SH'
#!/bin/sh
set -eu
[ "${FAKE_SCENARIO:-success}" != create_fail ] || exit 1
: >"${FAKE_MARKERS:?}/created"
printf '%s\n' "$*" >"$FAKE_MARKERS/created.args"
SH

cat >"$TOOLS/dropdb" <<'SH'
#!/bin/sh
set -eu
[ "${FAKE_SCENARIO:-success}" != cleanup_fail ] || exit 1
: >"${FAKE_MARKERS:?}/dropped"
printf '%s\n' "$*" >"$FAKE_MARKERS/dropped.args"
SH

/bin/chmod 0700 "$TOOLS"/*

make_fixture() {
  root=$1
  /bin/rm -rf "$root"
  storage="$root/source-storage"
  set_dir="$root/backups/sets/$SET_ID"
  /bin/mkdir -p "$storage/products/répertoire espace" "$storage/invoices" "$storage/seller" "$storage/pending" "$set_dir"
  printf 'image\n' >"$storage/products/répertoire espace/été|東京.png"
  printf '%%PDF-1.7\nfixture\n%%%%EOF\n' >"$storage/invoices/facture.pdf"
  printf '\211PNG\r\n\032\nlogo' >"$storage/seller/logo.png"
  printf 'pending\n' >"$storage/pending/à supprimer.bin"
  printf 'FAKE-DUMP\n' >"$set_dir/database.dump"
  db_sha=$(/usr/bin/shasum -a 256 "$set_dir/database.dump" | /usr/bin/awk '{print $1}')
  printf '%s  database.dump\n' "$db_sha" >"$set_dir/database.dump.sha256"
  "$STORAGE_SCRIPT" manifest "$storage" "$set_dir/storage.manifest.tsv"
  "$STORAGE_SCRIPT" archive "$storage" "$set_dir/storage.tar" "$set_dir/storage.manifest.tsv"
  storage_sha=$(/usr/bin/shasum -a 256 "$set_dir/storage.tar" | /usr/bin/awk '{print $1}')
  manifest_sha=$(/usr/bin/shasum -a 256 "$set_dir/storage.manifest.tsv" | /usr/bin/awk '{print $1}')
  db_size=$(/usr/bin/stat -f '%z' "$set_dir/database.dump")
  storage_size=$(/usr/bin/stat -f '%z' "$set_dir/storage.tar")
  file_count=$(/usr/bin/awk 'END {print NR+0}' "$set_dir/storage.manifest.tsv")
  source_bytes=$(/usr/bin/awk -F '\t' '{sum += $2} END {print sum+0}' "$set_dir/storage.manifest.tsv")
  /usr/bin/python3 - "$set_dir/metadata.json" "$db_size" "$db_sha" "$storage_size" "$storage_sha" "$manifest_sha" "$file_count" "$source_bytes" "$SET_ID" <<'PY'
import json, sys
path, db_size, db_sha, storage_size, storage_sha, manifest_sha, count, source_bytes, set_id = sys.argv[1:]
doc = {"format_version":1,"set_id":set_id,"source_stable":True,
"database":{"artifact":"database.dump","size_bytes":int(db_size),"sha256":db_sha},
"storage":{"artifact":"storage.tar","size_bytes":int(storage_size),"sha256":storage_sha},
"manifest":{"artifact":"storage.manifest.tsv","sha256":manifest_sha},
"storage_file_count":int(count),"storage_source_bytes":int(source_bytes),
"before_manifest_sha256":manifest_sha,"after_manifest_sha256":manifest_sha,
"validation":{"database_sha256":"PASS","pg_restore_list":"PASS","storage_sha256":"PASS","storage_archive":"PASS","storage_manifest":"PASS","metadata_json":"PASS"}}
open(path,"w",encoding="utf-8").write(json.dumps(doc)+"\n")
PY
  : >"$set_dir/COMPLETE"
  /bin/chmod 0700 "$root/backups" "$root/backups/sets" "$set_dir"
  /bin/chmod 0600 "$set_dir"/*
  printf 'localhost:5432:foodshop:test-user:test-secret\n' >"$root/backup.pgpass"
  /bin/chmod 0600 "$root/backup.pgpass"
}

run_restore() {
  root=$1
  scenario=$2
  shift 2
  /bin/mkdir -p "$root/markers"
  test_temp_free=107374182400
  [ "$scenario" != insufficient_space ] || test_temp_free=0
  FAKE_SCENARIO="$scenario" FAKE_MARKERS="$root/markers" FAKE_PGDATA="$PGDATA" \
  FAKE_STORAGE_SOURCE="$root/source-storage" FOODSHOP_TESTING=1 \
  FOODSHOP_TEST_TEMP_FREE_BYTES="$test_temp_free" FOODSHOP_TEST_TEMP_TOTAL_BYTES=214748364800 \
  FOODSHOP_TEST_PG_FREE_BYTES=107374182400 FOODSHOP_TEST_PG_TOTAL_BYTES=214748364800 \
  FOODSHOP_BACKUP_ROOT="$root/backups" FOODSHOP_PGPASSFILE="$root/backup.pgpass" FOODSHOP_PGUSER=test-user \
  FOODSHOP_PG_RESTORE="$TOOLS/pg_restore" FOODSHOP_PSQL="$TOOLS/psql" \
  FOODSHOP_CREATEDB="$TOOLS/createdb" FOODSHOP_DROPDB="$TOOLS/dropdb" \
  FOODSHOP_STORAGE_BACKUP_SCRIPT="$STORAGE_SCRIPT" "$RESTORE_SCRIPT" "$@"
}

run_status() {
  root=$1
  shift
  FOODSHOP_BACKUP_ROOT="$root/backups" FOODSHOP_STORAGE_BACKUP_SCRIPT="$STORAGE_SCRIPT" \
    FOODSHOP_PG_RESTORE="$TOOLS/pg_restore" "$SCRIPTS_DIR/check-foodshop-backup.sh" "$@"
}

base="$WORK/success"
make_fixture "$base"
output=$(run_restore "$base" success --force)
printf '%s\n' "$output" | /usr/bin/grep -q "^PASS set=$SET_ID$" || fail "complete success"
[ -f "$base/markers/created" ] && [ -f "$base/markers/dropped" ] || fail "synthetic create/drop cycle"
/usr/bin/grep -Eq 'foodshop_restore_test_[0-9]{8}_[0-9]{6}_[0-9]+' "$base/markers/created.args" || fail "strict generated DB name"
[ "$(/usr/bin/jq -r '.result' "$base/backups/restore-tests/latest.json")" = PASS ] || fail "PASS state"
[ "$(/usr/bin/stat -f '%Lp' "$base/backups/restore-tests/latest.json")" = 600 ] || fail "state permissions"
[ ! -e "$base/backups/.foodshop-backup.lock" ] || fail "lock cleanup"
/usr/bin/grep 'storage_refs=PASS' "$base/backups/logs/foodshop-restore-test.log" >/dev/null || fail "storage validation report was not produced"
status_output=$(run_status "$base")
printf '%s\n' "$status_output" | /usr/bin/grep '^last_restore_test=HEALTHY$' >/dev/null || fail "restore status integration"
status_json=$(run_status "$base" --json)
printf '%s\n' "$status_json" | /usr/bin/jq -e '
  .format_version == 1 and .status == "HEALTHY" and .exit_code == 0 and
  .restore.status == "HEALTHY" and .restore.run_id != null and
  .restore.error_code == null and .reasons == []
' >/dev/null || fail "restore JSON healthy integration"
[ -z "$(/usr/bin/find "$base/backups/restore-tests" -name '*.tmp*' -print -quit)" ] || fail "state publication left temporary files"

/bin/cp "$base/backups/restore-tests/latest.json" "$base/latest.current"
/bin/cp "$base/backups/restore-tests/latest-success.json" "$base/latest-success.current"
/usr/bin/jq '.result="FAIL" | .error={"code":"synthetic","message":"synthetic"}' \
  "$base/latest.current" >"$base/backups/restore-tests/latest.json"
expect_failure run_status "$base"
status_output=$(run_status "$base" 2>/dev/null || true)
printf '%s\n' "$status_output" | /usr/bin/grep '^last_restore_test=CRITICAL$' >/dev/null || fail "failed restore is immediately critical"
set +e
status_json=$(run_status "$base" --json)
status_code=$?
set -e
[ "$status_code" -eq 2 ] || fail "failed restore JSON exit"
printf '%s\n' "$status_json" | /usr/bin/jq -e '
  .status == "CRITICAL" and .exit_code == 2 and
  .restore.status == "CRITICAL" and .restore.error_code == "synthetic" and
  .reasons == ["restore_last_failed"]
' >/dev/null || fail "failed restore JSON contract"

old_epoch=$(( $(/bin/date '+%s') - 2851200 ))
for file in latest.json latest-success.json; do
  /usr/bin/jq --argjson epoch "$old_epoch" '.result="PASS" | .completed_epoch=$epoch | .error=null' \
    "$base/latest-success.current" >"$base/backups/restore-tests/$file"
done
expect_failure run_status "$base"
status_output=$(run_status "$base" 2>/dev/null || true)
printf '%s\n' "$status_output" | /usr/bin/grep '^last_restore_test=WARNING$' >/dev/null || fail "33-day restore status warning"
set +e
status_json=$(run_status "$base" --json)
status_code=$?
set -e
[ "$status_code" -eq 1 ] || fail "33-day restore JSON exit"
printf '%s\n' "$status_json" | /usr/bin/jq -e '
  .status == "WARNING" and .exit_code == 1 and .reasons == ["restore_stale_warning"]
' >/dev/null || fail "33-day restore JSON contract"

very_old_epoch=$(( $(/bin/date '+%s') - 3110400 ))
for file in latest.json latest-success.json; do
  /usr/bin/jq --argjson epoch "$very_old_epoch" '.result="PASS" | .completed_epoch=$epoch | .error=null' \
    "$base/latest-success.current" >"$base/backups/restore-tests/$file"
done
expect_failure run_status "$base"
status_output=$(run_status "$base" 2>/dev/null || true)
printf '%s\n' "$status_output" | /usr/bin/grep '^last_restore_test=CRITICAL$' >/dev/null || fail "36-day restore status critical"
set +e
status_json=$(run_status "$base" --json)
status_code=$?
set -e
[ "$status_code" -eq 2 ] || fail "36-day restore JSON exit"
printf '%s\n' "$status_json" | /usr/bin/jq -e '
  .status == "CRITICAL" and .exit_code == 2 and .reasons == ["restore_stale_critical"]
' >/dev/null || fail "36-day restore JSON contract"
/bin/cp "$base/latest.current" "$base/backups/restore-tests/latest.json"
/bin/cp "$base/latest-success.current" "$base/backups/restore-tests/latest-success.json"

output=$(run_restore "$base" success)
printf '%s\n' "$output" | /usr/bin/grep -q '^SKIP month=' || fail "monthly idempotence"
run_restore "$base" success --force >/dev/null || fail "force bypasses monthly idempotence"

for scenario in restore_fail migration_mismatch tables_mismatch count_mismatch not_valid_mismatch invalid_index sequence_inconsistent db_ref_missing db_sha_mismatch create_fail null_digest malformed_row unknown_type; do
  root="$WORK/$scenario"
  make_fixture "$root"
  expect_failure run_restore "$root" "$scenario" --force
  [ "$(/usr/bin/jq -r '.result' "$root/backups/restore-tests/latest.json")" = FAIL ] || fail "$scenario failure state"
done

# True storage orphans are reported but no longer make an otherwise valid
# restore fail. Missing references and SHA mismatches above remain blocking.
root="$WORK/orphan-warning"
make_fixture "$root"
run_restore "$root" orphan --force >/dev/null
[ "$('/usr/bin/jq' -r '.result' "$root/backups/restore-tests/latest.json")" = PASS ] || fail "orphan warning result"
/usr/bin/grep -q 'orphans=1' "$root/backups/logs/foodshop-restore-test.log" || fail "orphan warning inventory"

root="$WORK/legacy-pipe-output"
make_fixture "$root"
set +e
legacy_output=$(run_restore "$root" legacy_pipe_output --force 2>&1)
legacy_status=$?
set -e
[ "$legacy_status" -ne 0 ] || fail "legacy pipe-delimited references unexpectedly succeeded"
printf '%s\n' "$legacy_output" | /usr/bin/grep 'Could not open file.*storage-validation.json' >/dev/null && fail "secondary jq error masked parser failure"
[ "$(/usr/bin/jq -r '.error.code' "$root/backups/restore-tests/latest.json")" = storage_consistency ] || fail "legacy delimiter failure code"

root="$WORK/cleanup-fail"
make_fixture "$root"
expect_failure run_restore "$root" cleanup_fail --force
[ "$(/usr/bin/jq -r '.cleanup' "$root/backups/restore-tests/latest.json")" = FAIL ] || fail "cleanup failure state"

root="$WORK/collision"
make_fixture "$root"
expect_failure run_restore "$root" collision --force
[ ! -e "$root/markers/created" ] && [ ! -e "$root/markers/dropped" ] || fail "collision must not create or drop"

root="$WORK/space"
make_fixture "$root"
expect_failure run_restore "$root" insufficient_space --force
[ ! -e "$root/markers/created" ] || fail "insufficient space reached createdb"

root="$WORK/keep"
make_fixture "$root"
expect_failure run_restore "$root" invalid_index --force --keep-on-failure
[ -f "$root/markers/created" ] && [ ! -f "$root/markers/dropped" ] || fail "keep-on-failure DB behavior"
temp_path=$(/usr/bin/find "${TMPDIR:-/tmp}" -maxdepth 1 -type d -name 'foodshop-restore-test.*' -newer "$root/markers/created" | /usr/bin/head -n 1)
[ -n "$temp_path" ] || fail "keep-on-failure temp directory"
[ ! -e "$temp_path/pgpass" ] || fail "keep-on-failure retained credentials"
/bin/rm -rf -- "$temp_path"

root="$WORK/bad-db-sha"
make_fixture "$root"
printf 'corruption\n' >>"$root/backups/sets/$SET_ID/database.dump"
expect_failure run_restore "$root" success --force
[ ! -e "$root/markers/created" ] || fail "bad SHA reached createdb"

root="$WORK/invalid-dump"
make_fixture "$root"
set_dir="$root/backups/sets/$SET_ID"
printf 'INVALID DUMP\n' >"$set_dir/database.dump"
invalid_sha=$(/usr/bin/shasum -a 256 "$set_dir/database.dump" | /usr/bin/awk '{print $1}')
invalid_size=$(/usr/bin/stat -f '%z' "$set_dir/database.dump")
printf '%s  database.dump\n' "$invalid_sha" >"$set_dir/database.dump.sha256"
/usr/bin/jq --arg sha "$invalid_sha" --argjson size "$invalid_size" '.database.sha256=$sha | .database.size_bytes=$size' \
  "$set_dir/metadata.json" >"$set_dir/metadata.json.tmp"
/bin/mv "$set_dir/metadata.json.tmp" "$set_dir/metadata.json"
expect_failure run_restore "$root" success --force
[ ! -e "$root/markers/created" ] || fail "invalid dump reached createdb"

root="$WORK/bad-storage-sha"
make_fixture "$root"
printf '%064d  storage.tar\n' 0 >"$root/backups/sets/$SET_ID/storage.tar.sha256"
expect_failure run_restore "$root" success --force
[ ! -e "$root/markers/created" ] || fail "bad storage SHA reached createdb"

root="$WORK/lock"
make_fixture "$root"
/bin/mkdir "$root/backups/.foodshop-backup.lock"
printf '999999\n' >"$root/backups/.foodshop-backup.lock/pid"
expect_failure run_restore "$root" success --force
[ -d "$root/backups/.foodshop-backup.lock" ] || fail "stale lock was removed"

root="$WORK/concurrent-lock"
make_fixture "$root"
/bin/mkdir "$root/backups/.foodshop-backup.lock"
printf '%s\n' "$$" >"$root/backups/.foodshop-backup.lock/pid"
expect_failure run_restore "$root" success --force
[ -d "$root/backups/.foodshop-backup.lock" ] || fail "concurrent lock was removed"

root="$WORK/invalid-set-name"
make_fixture "$root"
expect_failure run_restore "$root" success --force --set '../foodshop'
[ ! -e "$root/markers/created" ] || fail "free set path accepted"

if /usr/bin/grep -R -n 'test-secret' "$base/backups/logs" "$base/backups/restore-tests" >/dev/null 2>&1; then
  fail "secret leaked into log or state"
fi

echo "PASS test-foodshop-restore-test"
