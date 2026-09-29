#!/bin/sh

set -u
umask 077

PATH=/usr/bin:/bin:/usr/sbin:/sbin
TZ=Europe/Zurich
export PATH TZ

DATE=/bin/date
HOSTNAME=/bin/hostname
JQ=/usr/bin/jq
MKDIR=/bin/mkdir
PYTHON3=/usr/bin/python3
RM=/bin/rm
SHASUM=${FOODSHOP_SHASUM:-/usr/bin/shasum}
STAT=${FOODSHOP_STAT:-/usr/bin/stat}
BSDTAR=${FOODSHOP_BSDTAR:-/usr/bin/bsdtar}
PG_RESTORE=${FOODSHOP_PG_RESTORE:-/Applications/Postgres.app/Contents/Versions/17/bin/pg_restore}
PSQL=${FOODSHOP_PSQL:-/Applications/Postgres.app/Contents/Versions/17/bin/psql}
CREATEDB=${FOODSHOP_CREATEDB:-/Applications/Postgres.app/Contents/Versions/17/bin/createdb}
DROPDB=${FOODSHOP_DROPDB:-/Applications/Postgres.app/Contents/Versions/17/bin/dropdb}

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
STORAGE_BACKUP=${FOODSHOP_STORAGE_BACKUP_SCRIPT:-"$SCRIPT_DIR/backup-storage.sh"}
BACKUP_ROOT=${FOODSHOP_BACKUP_ROOT:-"$HOME/Library/Application Support/FoodShop/backups"}
SETS_DIR="$BACKUP_ROOT/sets"
LOCK_DIR="$BACKUP_ROOT/.foodshop-backup.lock"
RESTORE_STATE_ROOT=${FOODSHOP_RESTORE_STATE_ROOT:-$BACKUP_ROOT}
RESTORE_STATE_DIR="$RESTORE_STATE_ROOT/restore-tests"
HISTORY_DIR="$RESTORE_STATE_DIR/history"
LOG_DIR="$BACKUP_ROOT/logs"
LOG_FILE="$LOG_DIR/foodshop-restore-test.log"
SOURCE_PGPASS=${FOODSHOP_PGPASSFILE:-"$HOME/Library/Application Support/FoodShop/backup.pgpass"}
PGHOST=${FOODSHOP_PGHOST:-localhost}
PGPORT=${FOODSHOP_PGPORT:-5432}
PGUSER=${FOODSHOP_PGUSER:-$(/usr/bin/id -un)}

FORCE=0
KEEP_ON_FAILURE=0
REQUESTED_SET=
LOCK_HELD=0
TEMP_DIR=
TEMP_PGPASS=
DB_NAME=
DB_CREATED=0
SET_DIR=
SET_ID=
RESULT=FAIL
ERROR_CODE=unexpected_failure
ERROR_MESSAGE="restore test stopped unexpectedly"
START_EPOCH=$($DATE '+%s')
RUN_ID="foodshop-restore-$($DATE '+%Y%m%d-%H%M%S')-$$"
CURRENT_MONTH=$($DATE '+%Y-%m')

usage() {
  echo "Usage: $0 [--force] [--keep-on-failure] [--set FOODSHOP_BACKUP_ID]" >&2
  exit 64
}

while [ "$#" -gt 0 ]; do
  case $1 in
    --force) FORCE=1 ;;
    --keep-on-failure) KEEP_ON_FAILURE=1 ;;
    --set)
      [ "$#" -ge 2 ] || usage
      REQUESTED_SET=$2
      shift
      ;;
    --database-name|--dbname|--database-name=*|--dbname=*) usage ;;
    *) usage ;;
  esac
  shift
done

timestamp() {
  "$DATE" '+%Y-%m-%dT%H:%M:%S%z'
}

log() {
  log_level=$1
  shift
  printf '%s %s %s\n' "$(timestamp)" "$log_level" "$*" >>"$LOG_FILE"
}

fail() {
  ERROR_CODE=$1
  ERROR_MESSAGE=$2
  log FAILURE "run=$RUN_ID code=$ERROR_CODE message=$ERROR_MESSAGE set=${SET_ID:-NONE}"
  return 1
}

strict_set_name() {
  printf '%s\n' "$1" | /usr/bin/grep -Eq '^foodshop-([0-9]{8}-[0-9]{6}|[0-9]{8}T[0-9]{6}Z-[0-9a-f]{16})$'
}

strict_db_name() {
  printf '%s\n' "$1" | /usr/bin/grep -Eq '^foodshop_restore_test_[0-9]{8}_[0-9]{6}_[0-9]+$'
}

prepare_directories() {
  "$MKDIR" -p "$LOG_DIR" "$RESTORE_STATE_DIR" "$HISTORY_DIR"
  /bin/chmod 0700 "$BACKUP_ROOT" "$LOG_DIR" "$RESTORE_STATE_DIR" "$HISTORY_DIR"
  : >>"$LOG_FILE"
  /bin/chmod 0600 "$LOG_FILE"
}

acquire_lock() {
  if "$MKDIR" "$LOCK_DIR" 2>/dev/null; then
    LOCK_HELD=1
    printf '%s\n' "$$" >"$LOCK_DIR/pid"
    timestamp >"$LOCK_DIR/started_at"
    "$HOSTNAME" >"$LOCK_DIR/hostname"
    /bin/chmod 0700 "$LOCK_DIR"
    /bin/chmod 0600 "$LOCK_DIR/pid" "$LOCK_DIR/started_at" "$LOCK_DIR/hostname"
    return 0
  fi
  lock_pid=
  [ ! -f "$LOCK_DIR/pid" ] || IFS= read -r lock_pid <"$LOCK_DIR/pid" || lock_pid=
  case $lock_pid in
    ''|*[!0-9]*) fail lock_unreadable "global backup lock exists without a valid PID; manual inspection required" ;;
    *)
      if /bin/kill -0 "$lock_pid" 2>/dev/null; then
        fail concurrent_run "backup or restore test already running"
      else
        fail stale_lock "stale global backup lock requires manual inspection"
      fi
      ;;
  esac
}

release_lock() {
  [ "$LOCK_HELD" -eq 1 ] || return 0
  "$RM" -f -- "$LOCK_DIR/pid" "$LOCK_DIR/started_at" "$LOCK_DIR/hostname" || return 1
  /bin/rmdir "$LOCK_DIR" || return 1
  LOCK_HELD=0
}

required_layout_passes() {
  "$PYTHON3" - "$1" <<'PY'
import pathlib, sys
expected = {"database.dump", "database.dump.sha256", "storage.tar", "storage.tar.sha256",
            "storage.manifest.tsv", "metadata.json", "COMPLETE"}
root = pathlib.Path(sys.argv[1])
actual = {entry.name for entry in root.iterdir()}
if actual != expected or any(not (root / name).is_file() for name in expected):
    raise SystemExit(1)
PY
}

metadata_passes() {
  mp_dir=$1
  mp_name=${mp_dir##*/}
  "$JQ" -e --arg id "$mp_name" '
    (.format_version == 1 or .format_version == 2) and .set_id == $id and .source_stable == true and
    .database.artifact == "database.dump" and .storage.artifact == "storage.tar" and
    .manifest.artifact == "storage.manifest.tsv" and
    .validation.database_sha256 == "PASS" and .validation.pg_restore_list == "PASS" and
    .validation.storage_sha256 == "PASS" and .validation.storage_archive == "PASS" and
    .validation.storage_manifest == "PASS" and .validation.metadata_json == "PASS" and
    (if .format_version == 2 then .schema_version == 2 and
      (.release_id | type == "string" and length >= 7) and
      (.migration_terminal | type == "string" and length > 0)
    else true end)
  ' "$mp_dir/metadata.json" >/dev/null 2>&1 || return 1
  mp_db_size=$("$STAT" -f '%z' "$mp_dir/database.dump")
  mp_storage_size=$("$STAT" -f '%z' "$mp_dir/storage.tar")
  mp_db_sha=$("$SHASUM" -a 256 "$mp_dir/database.dump" | /usr/bin/awk '{print $1}')
  mp_storage_sha=$("$SHASUM" -a 256 "$mp_dir/storage.tar" | /usr/bin/awk '{print $1}')
  mp_manifest_sha=$("$SHASUM" -a 256 "$mp_dir/storage.manifest.tsv" | /usr/bin/awk '{print $1}')
  mp_files=$(/usr/bin/awk 'END {print NR + 0}' "$mp_dir/storage.manifest.tsv")
  mp_bytes=$(/usr/bin/awk -F '\t' '{sum += $2} END {printf "%.0f\n", sum + 0}' "$mp_dir/storage.manifest.tsv")
  [ "$("$JQ" -r '.database.size_bytes' "$mp_dir/metadata.json")" = "$mp_db_size" ] &&
    [ "$("$JQ" -r '.database.sha256' "$mp_dir/metadata.json")" = "$mp_db_sha" ] &&
    [ "$("$JQ" -r '.storage.size_bytes' "$mp_dir/metadata.json")" = "$mp_storage_size" ] &&
    [ "$("$JQ" -r '.storage.sha256' "$mp_dir/metadata.json")" = "$mp_storage_sha" ] &&
    [ "$("$JQ" -r '.manifest.sha256' "$mp_dir/metadata.json")" = "$mp_manifest_sha" ] &&
    [ "$("$JQ" -r '.storage_file_count' "$mp_dir/metadata.json")" = "$mp_files" ] &&
    [ "$("$JQ" -r '.storage_source_bytes' "$mp_dir/metadata.json")" = "$mp_bytes" ]
}

validate_set() {
  vs_dir=$1
  [ -d "$vs_dir" ] && strict_set_name "${vs_dir##*/}" && [ -f "$vs_dir/COMPLETE" ] || return 1
  required_layout_passes "$vs_dir" || return 1
  metadata_passes "$vs_dir" || return 1
  vs_db_recorded=$(/bin/cat "$vs_dir/database.dump.sha256")
  vs_db_computed=$("$SHASUM" -a 256 "$vs_dir/database.dump" | /usr/bin/awk '{print $1}')
  [ "$vs_db_recorded" = "$vs_db_computed  database.dump" ] || return 1
  "$PG_RESTORE" --list "$vs_dir/database.dump" >/dev/null 2>&1 || return 1
  "$STORAGE_BACKUP" validate "$vs_dir/storage.tar" "$vs_dir/storage.manifest.tsv" "$vs_dir/storage.tar.sha256" >/dev/null 2>&1
}

select_set() {
  if [ -n "$REQUESTED_SET" ]; then
    strict_set_name "$REQUESTED_SET" || { fail invalid_set_name "--set must use a supported FoodShop backup ID"; return 1; }
    candidate="$SETS_DIR/$REQUESTED_SET"
    validate_set "$candidate" || { fail invalid_set "requested set is missing or invalid"; return 1; }
    SET_DIR=$candidate
    SET_ID=$REQUESTED_SET
    return 0
  fi
  selection=$(/usr/bin/mktemp "${TMPDIR:-/tmp}/foodshop-restore-selection.XXXXXX") || return 1
  : >"$selection"
  for candidate in "$SETS_DIR"/foodshop-*; do
    [ -d "$candidate" ] || continue
    strict_set_name "${candidate##*/}" || continue
    printf '%s\n' "$candidate" >>"$selection"
  done
  /usr/bin/sort -r "$selection" -o "$selection"
  while IFS= read -r candidate; do
    [ -n "$candidate" ] || continue
    if validate_set "$candidate"; then
      SET_DIR=$candidate
      SET_ID=${candidate##*/}
      break
    fi
  done <"$selection"
  "$RM" -f -- "$selection"
  [ -n "$SET_DIR" ] || { fail no_valid_set "no complete valid backup set found"; return 1; }
}

already_succeeded_this_month() {
  [ -f "$RESTORE_STATE_DIR/latest-success.json" ] || return 1
  [ "$("$JQ" -r '.month // empty' "$RESTORE_STATE_DIR/latest-success.json" 2>/dev/null)" = "$CURRENT_MONTH" ]
}

create_temp_environment() {
  TEMP_DIR=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-restore-test.XXXXXX") || return 1
  /bin/chmod 0700 "$TEMP_DIR"
  "$MKDIR" "$TEMP_DIR/storage" "$TEMP_DIR/single"
  /bin/chmod 0700 "$TEMP_DIR/storage" "$TEMP_DIR/single"
}

prepare_pgpass() {
  [ -f "$SOURCE_PGPASS" ] && [ "$("$STAT" -f '%Lp' "$SOURCE_PGPASS")" = 600 ] || return 1
  TEMP_PGPASS="$TEMP_DIR/pgpass"
  "$PYTHON3" - "$SOURCE_PGPASS" "$TEMP_PGPASS" "$PGHOST" "$PGPORT" "$PGUSER" "$DB_NAME" <<'PY'
import os, sys

source, target, host, port, user, temporary_db = sys.argv[1:]

def fields(line):
    result, current, escaped = [], [], False
    for char in line.rstrip("\n"):
        if escaped:
            current.append(char); escaped = False
        elif char == "\\":
            escaped = True
        elif char == ":":
            result.append("".join(current)); current = []
        else:
            current.append(char)
    if escaped:
        current.append("\\")
    result.append("".join(current))
    return result

record = None
with open(source, encoding="utf-8") as stream:
    for raw in stream:
        if not raw.strip() or raw.lstrip().startswith("#"):
            continue
        parsed = fields(raw)
        if len(parsed) == 5 and parsed[0] in (host, "*") and parsed[1] in (port, "*") and parsed[2] in ("foodshop", "*") and parsed[3] in (user, "*"):
            record = parsed
            break
if record is None:
    raise SystemExit(1)

def escape(value):
    return value.replace("\\", "\\\\").replace(":", "\\:")

password = record[4]
with open(target, "w", encoding="utf-8", newline="\n") as stream:
    for database in ("postgres", temporary_db):
        stream.write(":".join(map(escape, (host, port, database, user, password))) + "\n")
os.chmod(target, 0o600)
PY
  [ "$?" -eq 0 ] && [ "$("$STAT" -f '%Lp' "$TEMP_PGPASS")" = 600 ] || return 1
  PGPASSFILE=$TEMP_PGPASS
  export PGPASSFILE
}

psql_query() {
  pq_database=$1
  pq_sql=$2
  "$PSQL" --no-psqlrc --set=ON_ERROR_STOP=1 --host="$PGHOST" --port="$PGPORT" --username="$PGUSER" \
    --dbname="$pq_database" --tuples-only --no-align --quiet \
    --field-separator="$(printf '\t')" --pset=null='\N' --command="$pq_sql"
}

derive_dump_expectations() {
  "$PG_RESTORE" --list "$SET_DIR/database.dump" >"$TEMP_DIR/toc.list" || return 1
  "$PG_RESTORE" --schema-only --file="$TEMP_DIR/schema.sql" "$SET_DIR/database.dump" || return 1
  "$PYTHON3" - "$TEMP_DIR/toc.list" "$TEMP_DIR/schema.sql" "$TEMP_DIR" <<'PY'
import pathlib, re, sys
toc, schema, output = map(pathlib.Path, sys.argv[1:])
tables, sequences = set(), set()
for line in toc.read_text(encoding="utf-8", errors="replace").splitlines():
    if line.startswith(";"):
        continue
    match = re.search(r"\bTABLE public ([^ ]+) ", line)
    if match and "TABLE DATA" not in line:
        tables.add(match.group(1))
    match = re.search(r"\bSEQUENCE public ([^ ]+) ", line)
    if match and "SEQUENCE SET" not in line:
        sequences.add(match.group(1))
(output / "expected-tables.txt").write_text("".join(f"{name}\n" for name in sorted(tables)), encoding="utf-8")
(output / "expected-sequences.txt").write_text("".join(f"{name}\n" for name in sorted(sequences)), encoding="utf-8")
sql = schema.read_text(encoding="utf-8", errors="replace")
not_valid = []
for statement in re.findall(r"ALTER TABLE(?: ONLY)? public\.[^;]+;", sql, re.S):
    if "NOT VALID" not in statement:
        continue
    match = re.search(r"ALTER TABLE(?: ONLY)? public\.([^\s]+)\s+ADD CONSTRAINT ([^\s]+)", statement, re.S)
    if not match:
        raise SystemExit("unable to parse NOT VALID constraint")
    not_valid.append(f"{match.group(1)}.{match.group(2)}")
(output / "expected-not-valid.txt").write_text("".join(f"{name}\n" for name in sorted(set(not_valid))), encoding="utf-8")
foreign_keys = len(re.findall(r"\bFOREIGN KEY\s*\(", sql))
(output / "expected-fk-count.txt").write_text(f"{foreign_keys}\n", encoding="utf-8")
PY
  for table in products users orders order_items invoices schema_migrations; do
    "$PG_RESTORE" --data-only --table="$table" --file=- "$SET_DIR/database.dump" \
      >"$TEMP_DIR/data-$table.sql" 2>/dev/null || return 1
    "$PYTHON3" - "$table" "$TEMP_DIR/expected-counts.txt" "$TEMP_DIR/data-$table.sql" <<'PY' || return 1
import sys
table, output, input_path = sys.argv[1:]
inside = False
rows = []
for line in open(input_path, encoding="utf-8", errors="replace"):
    if line.startswith("COPY "):
        inside = True
    elif inside and line.rstrip("\n") == r"\.":
        inside = False
    elif inside:
        rows.append(line.rstrip("\n"))
with open(output, "a", encoding="utf-8") as stream:
    stream.write(f"{table}={len(rows)}\n")
if table == "schema_migrations":
    if not rows:
        raise SystemExit(1)
    versions = [row.split("\t", 1)[0] for row in rows]
    with open(output + ".migration", "w", encoding="utf-8") as stream:
        stream.write(f"{len(rows)}|{sorted(versions)[-1]}\n")
PY
  done
}

check_version_compatibility() {
  client_major=$("$PG_RESTORE" --version | /usr/bin/sed -E 's/.* ([0-9]+)(\..*)?$/\1/')
  server_number=$(psql_query postgres '/* foodshop:server-version */ SHOW server_version_num') || return 1
  server_major=$((server_number / 10000))
  [ "$client_major" = "$server_major" ]
}

check_space_for_path() {
  cs_path=$1
  cs_needed=$2
  cs_kind=$3
  if [ "${FOODSHOP_TESTING:-0}" = 1 ]; then
    case $cs_kind in
      temp) cs_free=${FOODSHOP_TEST_TEMP_FREE_BYTES:-0}; cs_total=${FOODSHOP_TEST_TEMP_TOTAL_BYTES:-1} ;;
      postgres) cs_free=${FOODSHOP_TEST_PG_FREE_BYTES:-0}; cs_total=${FOODSHOP_TEST_PG_TOTAL_BYTES:-1} ;;
    esac
  else
    set -- $(/bin/df -k "$cs_path" | /usr/bin/awk 'NR==2 {print $2, $4}')
    cs_total=$(( $1 * 1024 ))
    cs_free=$(( $2 * 1024 ))
  fi
  cs_projected=$((cs_free - cs_needed))
  [ "$cs_free" -ge "$cs_needed" ] && [ "$cs_projected" -ge $((cs_total / 10)) ]
}

check_space() {
  storage_bytes=$("$JQ" -r '.storage_source_bytes' "$SET_DIR/metadata.json")
  dump_bytes=$("$JQ" -r '.database.size_bytes' "$SET_DIR/metadata.json")
  db_estimate=$((dump_bytes * 100))
  [ "$db_estimate" -ge 104857600 ] || db_estimate=104857600
  margin=1073741824
  check_space_for_path "$TEMP_DIR" $((storage_bytes + dump_bytes + margin)) temp || return 1
  data_directory=$(psql_query postgres '/* foodshop:data-directory */ SHOW data_directory') || return 1
  [ -d "$data_directory" ] || [ "${FOODSHOP_TESTING:-0}" = 1 ] || return 1
  check_space_for_path "$data_directory" $((db_estimate + margin)) postgres
}

database_exists() {
  strict_db_name "$DB_NAME" || return 1
  psql_query postgres "/* foodshop:database-exists */ SELECT 1 FROM pg_database WHERE datname = '$DB_NAME'"
}

create_database() {
  "$CREATEDB" --host="$PGHOST" --port="$PGPORT" --username="$PGUSER" --maintenance-db=postgres \
    --template=template0 --encoding=UTF8 "$DB_NAME" || return 1
  DB_CREATED=1
}

restore_database() {
  "$PG_RESTORE" --exit-on-error --single-transaction --no-owner --no-privileges \
    --host="$PGHOST" --port="$PGPORT" --username="$PGUSER" --dbname="$DB_NAME" "$SET_DIR/database.dump"
}

compare_query_to_file() {
  cq_sql=$1
  cq_expected=$2
  cq_actual=$3
  psql_query "$DB_NAME" "$cq_sql" | /usr/bin/sort >"$cq_actual" || return 1
  /usr/bin/sort "$cq_expected" -o "$cq_expected"
  /usr/bin/cmp -s "$cq_expected" "$cq_actual"
}

validate_database() {
  actual_migration=$(psql_query "$DB_NAME" '/* foodshop:migrations */ SELECT COUNT(*)::text || chr(124) || MAX(version) FROM schema_migrations') || return 1
  [ "$actual_migration" = "$(/bin/cat "$TEMP_DIR/expected-counts.txt.migration")" ] || return 1
  compare_query_to_file '/* foodshop:tables */ SELECT tablename FROM pg_tables WHERE schemaname='"'"'public'"'"' ORDER BY tablename' \
    "$TEMP_DIR/expected-tables.txt" "$TEMP_DIR/actual-tables.txt" || return 1
  psql_query "$DB_NAME" '/* foodshop:counts */ SELECT '"'"'products='"'"'||COUNT(*) FROM products UNION ALL SELECT '"'"'users='"'"'||COUNT(*) FROM users UNION ALL SELECT '"'"'orders='"'"'||COUNT(*) FROM orders UNION ALL SELECT '"'"'order_items='"'"'||COUNT(*) FROM order_items UNION ALL SELECT '"'"'invoices='"'"'||COUNT(*) FROM invoices UNION ALL SELECT '"'"'schema_migrations='"'"'||COUNT(*) FROM schema_migrations' \
    | /usr/bin/sort >"$TEMP_DIR/actual-counts.txt" || return 1
  /usr/bin/sort "$TEMP_DIR/expected-counts.txt" -o "$TEMP_DIR/expected-counts.txt"
  /usr/bin/cmp -s "$TEMP_DIR/expected-counts.txt" "$TEMP_DIR/actual-counts.txt" || return 1
  compare_query_to_file '/* foodshop:not-valid */ SELECT c.conrelid::regclass::text || '"'"'.'"'"' || c.conname FROM pg_constraint c JOIN pg_namespace n ON n.oid=c.connamespace WHERE n.nspname='"'"'public'"'"' AND NOT c.convalidated ORDER BY 1' \
    "$TEMP_DIR/expected-not-valid.txt" "$TEMP_DIR/actual-not-valid.txt" || return 1
  fk_result=$(psql_query "$DB_NAME" '/* foodshop:foreign-keys */ SELECT COUNT(*)::text || chr(124) || COUNT(*) FILTER (WHERE NOT convalidated)::text FROM pg_constraint c JOIN pg_namespace n ON n.oid=c.connamespace WHERE n.nspname='"'"'public'"'"' AND c.contype='"'"'f'"'"'') || return 1
  [ "$fk_result" = "$(/bin/cat "$TEMP_DIR/expected-fk-count.txt")|0" ] || return 1
  [ -z "$(psql_query "$DB_NAME" '/* foodshop:invalid-indexes */ SELECT c.relname FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='"'"'public'"'"' AND (NOT i.indisvalid OR NOT i.indisready) ORDER BY c.relname')" ] || return 1
  compare_query_to_file '/* foodshop:sequences */ SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='"'"'public'"'"' AND c.relkind='"'"'S'"'"' ORDER BY c.relname' \
    "$TEMP_DIR/expected-sequences.txt" "$TEMP_DIR/actual-sequences.txt" || return 1
  cat >"$TEMP_DIR/check-sequences.sql" <<'SQL'
/* foodshop:sequence-values */
DO $$
DECLARE r record; maximum numeric; current_value numeric; called boolean;
BEGIN
  FOR r IN
    SELECT ns.nspname AS table_schema, t.relname AS table_name, a.attname AS column_name,
           sns.nspname AS sequence_schema, s.relname AS sequence_name
    FROM pg_class s
    JOIN pg_namespace sns ON sns.oid=s.relnamespace
    JOIN pg_depend d ON d.objid=s.oid AND d.classid='pg_class'::regclass AND d.refclassid='pg_class'::regclass
    JOIN pg_class t ON t.oid=d.refobjid
    JOIN pg_namespace ns ON ns.oid=t.relnamespace
    JOIN pg_attribute a ON a.attrelid=t.oid AND a.attnum=d.refobjsubid
    WHERE s.relkind='S' AND sns.nspname='public' AND d.deptype IN ('a','i')
  LOOP
    EXECUTE format('SELECT max(%I)::numeric FROM %I.%I', r.column_name, r.table_schema, r.table_name) INTO maximum;
    EXECUTE format('SELECT last_value::numeric,is_called FROM %I.%I', r.sequence_schema, r.sequence_name) INTO current_value, called;
    IF maximum IS NOT NULL AND ((called AND current_value < maximum) OR (NOT called AND current_value <= maximum)) THEN
      RAISE EXCEPTION 'sequence is behind owned column';
    END IF;
  END LOOP;
END $$;
SQL
  "$PSQL" --no-psqlrc --set=ON_ERROR_STOP=1 --host="$PGHOST" --port="$PGPORT" --username="$PGUSER" \
    --dbname="$DB_NAME" --quiet --file="$TEMP_DIR/check-sequences.sql" >/dev/null || return 1
  extensions=$(psql_query "$DB_NAME" '/* foodshop:extensions */ SELECT extname FROM pg_extension ORDER BY extname') || return 1
  [ "$extensions" = plpgsql ] || return 1
  vd_tables=$(/usr/bin/awk 'END {print NR + 0}' "$TEMP_DIR/actual-tables.txt")
  vd_not_valid=$(/usr/bin/awk 'END {print NR + 0}' "$TEMP_DIR/actual-not-valid.txt")
  vd_sequences=$(/usr/bin/awk 'END {print NR + 0}' "$TEMP_DIR/actual-sequences.txt")
  log VALIDATION "database=$DB_NAME migrations=$actual_migration tables=$vd_tables counts=$(/usr/bin/tr '\n' ',' <"$TEMP_DIR/actual-counts.txt") not_valid=$vd_not_valid foreign_keys=$fk_result invalid_indexes=0 sequences=$vd_sequences extensions=$extensions"
}

extract_storage() {
  "$BSDTAR" -xf "$SET_DIR/storage.tar" -C "$TEMP_DIR/storage" || return 1
  "$STORAGE_BACKUP" manifest "$TEMP_DIR/storage" "$TEMP_DIR/restored.manifest.tsv" || return 1
  /usr/bin/cmp -s "$SET_DIR/storage.manifest.tsv" "$TEMP_DIR/restored.manifest.tsv"
}

load_storage_references() {
  psql_query "$DB_NAME" '/* foodshop:storage-references */ SELECT '"'"'product'"'"',image_path,'"'"''"'"' FROM products WHERE image_path IS NOT NULL UNION ALL SELECT '"'"'invoice_pdf'"'"',pdf_path,encode(pdf_sha256,'"'"'hex'"'"') FROM invoices WHERE pdf_path IS NOT NULL UNION ALL SELECT '"'"'seller_logo'"'"',logo_path,encode(logo_sha256,'"'"'hex'"'"') FROM seller_settings WHERE logo_path IS NOT NULL UNION ALL SELECT '"'"'invoice_seller_logo'"'"',seller_logo_path,encode(seller_logo_sha256,'"'"'hex'"'"') FROM invoices WHERE seller_logo_path IS NOT NULL ORDER BY 1,2' >"$TEMP_DIR/refs.tsv" || return 1
  psql_query "$DB_NAME" '/* foodshop:outbox */ SELECT storage_key FROM file_deletion_outbox WHERE processed_at IS NULL ORDER BY storage_key' >"$TEMP_DIR/pending-outbox.txt" || return 1
  psql_query "$DB_NAME" '/* foodshop:outbox-counts */ SELECT COUNT(*)::text || chr(124) || COUNT(*) FILTER (WHERE processed_at IS NULL)::text FROM file_deletion_outbox' >"$TEMP_DIR/outbox-counts.txt" || return 1
}

validate_storage_references() {
  "$PYTHON3" - "$TEMP_DIR/storage" "$SET_DIR/storage.manifest.tsv" "$TEMP_DIR/refs.tsv" \
    "$TEMP_DIR/pending-outbox.txt" "$TEMP_DIR/storage-validation.json" "$TEMP_DIR/single-choice.tsv" <<'PY' || return 1
import hashlib, json, pathlib, sys, unicodedata
root = pathlib.Path(sys.argv[1]).resolve()
manifest_path, refs_path, pending_path, report_path, choice_path = map(pathlib.Path, sys.argv[2:])
manifest = {}
for line in manifest_path.read_text(encoding="utf-8").splitlines():
    path, size, digest = line.split("\t")
    manifest[path] = (int(size), digest)
refs = []
known_kinds = {"product", "invoice_pdf", "seller_logo", "invoice_seller_logo"}
for line in refs_path.read_text(encoding="utf-8").splitlines():
    if not line: continue
    parts = line.split("\t")
    if len(parts) != 3: raise SystemExit("malformed storage reference row")
    kind, path, digest = parts
    if kind not in known_kinds:
        raise SystemExit("unknown storage reference type")
    if not path or path == r"\N" or any(character in path for character in ("\t", "\n", "\r", "\\")):
        raise SystemExit("invalid storage reference path")
    if kind == "product":
        if digest:
            raise SystemExit("product image unexpectedly has a database digest")
    elif len(digest) != 64 or any(character not in "0123456789abcdef" for character in digest):
        raise SystemExit("invalid or NULL database SHA-256")
    path = unicodedata.normalize("NFC", path)
    refs.append((kind, path, digest))
pending = set()
for line in pending_path.read_text(encoding="utf-8").splitlines():
    if not line or line == r"\N" or any(character in line for character in ("\t", "\n", "\r", "\\")):
        raise SystemExit("invalid pending outbox path")
    pending.add(unicodedata.normalize("NFC", line))
active = {path for _, path, _ in refs}
if active & pending:
    raise SystemExit("pending outbox key remains actively referenced")
missing = sorted(active - manifest.keys())
orphans = sorted(manifest.keys() - active - pending)
sha_checks = 0
for _, path, expected in refs:
    candidate = root / pathlib.PurePosixPath(path)
    if not candidate.is_file():
        raise SystemExit("referenced file missing")
    actual = hashlib.sha256(candidate.read_bytes()).hexdigest()
    if actual != manifest[path][1]:
        raise SystemExit("manifest SHA mismatch")
    if expected:
        sha_checks += 1
        if actual != expected:
            raise SystemExit("database SHA mismatch")
if missing:
    raise SystemExit("missing database reference")
preference = {"invoice_pdf": 0, "seller_logo": 1, "invoice_seller_logo": 2, "product": 3}
choices = sorted(refs, key=lambda item: (preference.get(item[0], 9), item[1]))
if choices:
    kind, path, digest = choices[0]
else:
    path = sorted(manifest)[0]; kind = "manifest"; digest = ""
pathlib.Path(choice_path).write_text(f"{kind}\t{path}\t{digest}\n", encoding="utf-8")
report = {"references_total": len(refs), "unique_paths": len(active), "present": len(active)-len(missing),
          "absent": len(missing), "orphans": len(orphans), "pending_outbox": len(pending), "sha_checks": sha_checks}
pathlib.Path(report_path).write_text(json.dumps(report, sort_keys=True) + "\n", encoding="utf-8")
PY
  [ -f "$TEMP_DIR/storage-validation.json" ] && [ -f "$TEMP_DIR/single-choice.tsv" ] || return 1
  vsr_metrics=$("$JQ" -r '"references_total="+(.references_total|tostring)+" unique_paths="+(.unique_paths|tostring)+" present="+(.present|tostring)+" absent="+(.absent|tostring)+" orphans="+(.orphans|tostring)+" pending_outbox="+(.pending_outbox|tostring)+" sha_checks="+(.sha_checks|tostring)' "$TEMP_DIR/storage-validation.json") || return 1
  vsr_outbox=$(/bin/cat "$TEMP_DIR/outbox-counts.txt")
  log VALIDATION "database=$DB_NAME storage_refs=PASS $vsr_metrics outbox=$vsr_outbox"
}

validate_single_file() {
  "$PYTHON3" - "$SET_DIR/storage.tar" "$SET_DIR/storage.manifest.tsv" "$TEMP_DIR/single-choice.tsv" "$TEMP_DIR/single/restored" <<'PY'
import hashlib, pathlib, sys, tarfile, unicodedata
archive_path, manifest_path, choice_path, output_path = map(pathlib.Path, sys.argv[1:])
kind, wanted, db_digest = choice_path.read_text(encoding="utf-8").rstrip("\n").split("\t")
manifest = {}
for line in manifest_path.read_text(encoding="utf-8").splitlines():
    path, size, digest = line.split("\t"); manifest[path] = (int(size), digest)
with tarfile.open(archive_path, "r:") as archive:
    matches = [member for member in archive.getmembers()
               if unicodedata.normalize("NFC", member.name.removeprefix("./")) == wanted]
    if len(matches) != 1 or not matches[0].isfile(): raise SystemExit(1)
    source = archive.extractfile(matches[0])
    if source is None: raise SystemExit(1)
    data = source.read()
if len(data) != manifest[wanted][0] or hashlib.sha256(data).hexdigest() != manifest[wanted][1]: raise SystemExit(1)
if db_digest and hashlib.sha256(data).hexdigest() != db_digest: raise SystemExit(1)
if kind == "invoice_pdf" and (not data.startswith(b"%PDF-") or not data.rstrip().endswith(b"%%EOF")): raise SystemExit(1)
output_path.write_bytes(data)
PY
}

cleanup_database() {
  [ "$DB_CREATED" -eq 1 ] || return 0
  strict_db_name "$DB_NAME" || return 1
  "$DROPDB" --host="$PGHOST" --port="$PGPORT" --username="$PGUSER" --maintenance-db=postgres "$DB_NAME" || {
    log CLEANUP "database=$DB_NAME drop=FAIL"
    return 1
  }
  log CLEANUP "database=$DB_NAME drop=PASS"
  DB_CREATED=0
}

safe_remove_temp() {
  [ -n "$TEMP_DIR" ] && [ -d "$TEMP_DIR" ] || return 0
  case $TEMP_DIR in
    "${TMPDIR:-/tmp}"/foodshop-restore-test.*) ;;
    *) return 1 ;;
  esac
  sr_path=$TEMP_DIR
  "$RM" -rf -- "$TEMP_DIR" || return 1
  log CLEANUP "temporary_storage=$sr_path removal=PASS"
  TEMP_DIR=
}

remove_temp_credentials() {
  [ -n "$TEMP_PGPASS" ] || return 0
  "$RM" -f -- "$TEMP_PGPASS"
  TEMP_PGPASS=
  unset PGPASSFILE
}

publish_state() {
  ps_result=$1
  ps_error=$2
  ps_message=$3
  ps_cleanup=$4
  completed_epoch=$($DATE '+%s')
  duration=$((completed_epoch - START_EPOCH))
  completed_utc=$($DATE -u '+%Y-%m-%dT%H:%M:%SZ')
  state_tmp="$RESTORE_STATE_DIR/.latest.json.tmp.$$"
  history="$HISTORY_DIR/$RUN_ID.json"
  "$PYTHON3" - "$state_tmp" "$RUN_ID" "$CURRENT_MONTH" "$completed_utc" "$completed_epoch" "$SET_ID" \
    "$ps_result" "$duration" "$ps_cleanup" "$ps_error" "$ps_message" \
    "${FOODSHOP_RESTORE_SOURCE:-local}" "${FOODSHOP_RESTIC_SNAPSHOT_ID:-}" <<'PY'
import json, os, sys
(path, run_id, month, completed, epoch, set_id, result, duration, cleanup, code, message, source, snapshot_id) = sys.argv[1:]
document = {"format_version": 1, "run_id": run_id, "month": month, "completed_at_utc": completed,
            "completed_epoch": int(epoch), "timezone": "Europe/Zurich", "set_id": set_id or None,
            "source": source, "snapshot_id": snapshot_id or None,
            "result": result, "duration_seconds": int(duration), "cleanup": cleanup,
            "error": None if result == "PASS" else {"code": code, "message": message}}
with open(path, "w", encoding="utf-8") as stream:
    json.dump(document, stream, ensure_ascii=False, sort_keys=True, indent=2); stream.write("\n")
os.chmod(path, 0o600)
PY
  /bin/cp "$state_tmp" "$history.tmp"
  /bin/chmod 0600 "$history.tmp"
  /bin/mv "$history.tmp" "$history"
  /bin/mv "$state_tmp" "$RESTORE_STATE_DIR/latest.json"
  if [ "$ps_result" = PASS ]; then
    success_tmp="$RESTORE_STATE_DIR/.latest-success.json.tmp.$$"
    /bin/cp "$RESTORE_STATE_DIR/latest.json" "$success_tmp"
    /bin/chmod 0600 "$success_tmp"
    /bin/mv "$success_tmp" "$RESTORE_STATE_DIR/latest-success.json"
  fi
  "$PYTHON3" - "$HISTORY_DIR" <<'PY'
import datetime, json, pathlib, sys
root = pathlib.Path(sys.argv[1])
today = datetime.datetime.now(datetime.timezone.utc)
month_index = today.year * 12 + today.month - 1 - 24
cutoff = datetime.datetime(month_index // 12, month_index % 12 + 1, 1, tzinfo=datetime.timezone.utc).timestamp()
for entry in root.glob("foodshop-restore-*.json"):
    try:
        completed = json.loads(entry.read_text(encoding="utf-8"))["completed_epoch"]
    except (OSError, ValueError, KeyError, TypeError):
        continue
    if completed < cutoff:
        entry.unlink()
PY
}

workflow() {
  [ -x "$PG_RESTORE" ] && [ -x "$PSQL" ] && [ -x "$CREATEDB" ] && [ -x "$DROPDB" ] && [ -x "$STORAGE_BACKUP" ] || {
    fail missing_tool "required restore tool is unavailable"; return 1; }
  acquire_lock || return 1
  select_set || return 1
  log START "run=$RUN_ID set=$SET_ID"
  create_temp_environment || { fail temp_environment "unable to create private temporary environment"; return 1; }
  derive_dump_expectations || { fail dump_expectations "unable to derive database expectations from dump"; return 1; }
  DB_NAME="foodshop_restore_test_$($DATE '+%Y%m%d_%H%M%S')_$$"
  strict_db_name "$DB_NAME" || { fail database_name "generated database name rejected"; return 1; }
  log PLAN "database=$DB_NAME set=$SET_ID"
  prepare_pgpass || { fail credentials "unable to prepare private PostgreSQL credentials"; return 1; }
  check_version_compatibility || { fail postgres_version "PostgreSQL major version mismatch"; return 1; }
  check_space || { fail insufficient_space "insufficient temporary or PostgreSQL disk space"; return 1; }
  collision=$(database_exists) || { fail collision_check "unable to inspect PostgreSQL database names"; return 1; }
  [ -z "$collision" ] || { fail database_collision "generated temporary database already exists"; return 1; }
  create_database || { fail create_database "temporary database creation failed"; return 1; }
  log VALIDATION "database=$DB_NAME create=PASS"
  restore_database || { fail restore_database "PostgreSQL restore failed"; return 1; }
  log VALIDATION "database=$DB_NAME pg_restore=PASS"
  validate_database || { fail validate_database "restored database validation failed"; return 1; }
  extract_storage || { fail extract_storage "restored storage differs from backup manifest"; return 1; }
  log VALIDATION "database=$DB_NAME storage_extract=PASS files=$("$JQ" -r '.storage_file_count' "$SET_DIR/metadata.json") bytes=$("$JQ" -r '.storage_source_bytes' "$SET_DIR/metadata.json") manifest=PASS"
  load_storage_references || { fail storage_references "unable to load restored storage references"; return 1; }
  validate_storage_references || { fail storage_consistency "restored database and storage are inconsistent"; return 1; }
  validate_single_file || { fail single_file "single-file restore validation failed"; return 1; }
  log VALIDATION "database=$DB_NAME single_file=PASS choice=$(/bin/cat "$TEMP_DIR/single-choice.tsv")"
  RESULT=PASS
  ERROR_CODE=
  ERROR_MESSAGE=
  return 0
}

handle_signal() {
  signal_code=$1
  ERROR_CODE=interrupted
  ERROR_MESSAGE="restore test interrupted by signal"
  remove_temp_credentials || true
  if [ "$KEEP_ON_FAILURE" -eq 0 ]; then
    cleanup_database || true
    safe_remove_temp || true
  fi
  release_lock || true
  publish_state FAIL "$ERROR_CODE" "$ERROR_MESSAGE" FAIL || true
  exit "$signal_code"
}

prepare_directories
trap 'handle_signal 129' HUP
trap 'handle_signal 130' INT
trap 'handle_signal 143' TERM
if [ "$FORCE" -eq 0 ] && already_succeeded_this_month; then
  log SKIP "successful restore test already exists month=$CURRENT_MONTH"
  echo "SKIP month=$CURRENT_MONTH"
  exit 0
fi

workflow
workflow_status=$?
cleanup_status=PASS
remove_temp_credentials || cleanup_status=FAIL

if [ "$workflow_status" -eq 0 ] || [ "$KEEP_ON_FAILURE" -eq 0 ]; then
  if ! cleanup_database; then cleanup_status=FAIL; ERROR_CODE=cleanup_database; ERROR_MESSAGE="temporary database cleanup failed"; fi
  if ! safe_remove_temp; then cleanup_status=FAIL; ERROR_CODE=cleanup_storage; ERROR_MESSAGE="temporary storage cleanup failed"; fi
fi
if ! release_lock; then cleanup_status=FAIL; ERROR_CODE=cleanup_lock; ERROR_MESSAGE="global backup lock cleanup failed"; fi

if [ "$workflow_status" -eq 0 ] && [ "$cleanup_status" = PASS ]; then
  publish_state PASS "" "" PASS
  log SUCCESS "run=$RUN_ID set=$SET_ID duration_seconds=$(($($DATE '+%s') - START_EPOCH))"
  echo "PASS set=$SET_ID"
  exit 0
fi

RESULT=FAIL
publish_state FAIL "$ERROR_CODE" "$ERROR_MESSAGE" "$cleanup_status"
echo "FAIL code=$ERROR_CODE" >&2
exit 1
