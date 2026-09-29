#!/bin/sh

set -eu
umask 077

PATH=/usr/bin:/bin:/usr/sbin:/sbin
export PATH

BSDTAR=${FOODSHOP_BSDTAR:-/usr/bin/bsdtar}
PYTHON3=/usr/bin/python3
SHASUM=${FOODSHOP_SHASUM:-/usr/bin/shasum}
MKDIR=/bin/mkdir
RM=/bin/rm

TEMP_ARCHIVE=
TEMP_SHA=
TEMP_EXTRACT=

usage() {
  cat >&2 <<'EOF'
Usage:
  backup-storage.sh manifest STORAGE_ROOT MANIFEST
  backup-storage.sh archive STORAGE_ROOT ARCHIVE MANIFEST
  backup-storage.sh validate ARCHIVE MANIFEST [SHA_FILE]
EOF
  exit 64
}

cleanup() {
  status=$?
  [ -z "$TEMP_ARCHIVE" ] || "$RM" -f -- "$TEMP_ARCHIVE"
  [ -z "$TEMP_SHA" ] || "$RM" -f -- "$TEMP_SHA"
  [ -z "$TEMP_EXTRACT" ] || "$RM" -rf -- "$TEMP_EXTRACT"
  exit "$status"
}

trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

require_tools() {
  [ -x "$BSDTAR" ] && [ -x "$PYTHON3" ] && [ -x "$SHASUM" ] || {
    echo "Required storage backup tools are unavailable" >&2
    exit 69
  }
}

generate_manifest() {
  gm_source_root=$1
  gm_output=$2
  [ -d "$gm_source_root" ] || {
    echo "Storage root is missing: $gm_source_root" >&2
    return 1
  }
  "$PYTHON3" - "$gm_source_root" "$gm_output" <<'PY'
import hashlib
import os
import stat
import sys
import unicodedata
from pathlib import Path

root = Path(sys.argv[1]).resolve(strict=True)
output = Path(sys.argv[2])
rows = []
seen = set()
for current, directories, files in os.walk(root, topdown=True, followlinks=False):
    directories.sort()
    files.sort()
    current_path = Path(current)
    for name in list(directories) + files:
        path = current_path / name
        mode = path.lstat().st_mode
        if stat.S_ISLNK(mode) or not (stat.S_ISDIR(mode) or stat.S_ISREG(mode)):
            raise SystemExit(f"Unsupported storage entry: {path.relative_to(root)}")
    for name in files:
        path = current_path / name
        relative = unicodedata.normalize("NFC", path.relative_to(root).as_posix())
        if "\t" in relative or "\n" in relative or "\r" in relative:
            raise SystemExit(f"Unsupported control character in storage path: {relative!r}")
        if relative in seen:
            raise SystemExit(f"Duplicate canonical storage path: {relative}")
        seen.add(relative)
        digest = hashlib.sha256()
        size = 0
        with path.open("rb") as stream:
            while chunk := stream.read(1024 * 1024):
                digest.update(chunk)
                size += len(chunk)
        rows.append((relative, size, digest.hexdigest()))

rows.sort(key=lambda row: row[0].encode("utf-8"))
temporary = output.with_name(output.name + ".tmp")
with temporary.open("w", encoding="utf-8", newline="\n") as stream:
    for relative, size, digest in rows:
        stream.write(f"{relative}\t{size}\t{digest}\n")
os.chmod(temporary, 0o600)
os.replace(temporary, output)
PY
}

validate_archive_paths() {
  vap_archive=$1
  "$PYTHON3" - "$vap_archive" <<'PY'
import pathlib
import sys
import tarfile

archive = pathlib.Path(sys.argv[1])
with tarfile.open(archive, mode="r:") as content:
    for member in content.getmembers():
        name = member.name
        pure = pathlib.PurePosixPath(name)
        if pure.is_absolute() or ".." in pure.parts:
            raise SystemExit(f"Unsafe archive member: {name}")
        if not (member.isdir() or member.isfile()):
            raise SystemExit(f"Unsupported archive member type: {name}")
PY
}

validate_archive() {
  va_archive=$1
  va_manifest=$2
  va_sha_file=${3:-}
  [ -s "$va_archive" ] && [ -f "$va_manifest" ] || return 1
  "$BSDTAR" -tf "$va_archive" >/dev/null
  validate_archive_paths "$va_archive"

  if [ -n "$va_sha_file" ]; then
    [ -f "$va_sha_file" ] || return 1
    va_archive_base=${va_archive##*/}
    va_recorded=$(/bin/cat "$va_sha_file")
    va_computed=$("$SHASUM" -a 256 "$va_archive" | /usr/bin/awk '{print $1}')
    [ "$va_recorded" = "$va_computed  $va_archive_base" ] || return 1
  fi

  TEMP_EXTRACT=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-storage-validate.XXXXXX")
  /bin/chmod 0700 "$TEMP_EXTRACT"
  "$BSDTAR" -xf "$va_archive" -C "$TEMP_EXTRACT"
  va_extracted_manifest="$TEMP_EXTRACT/.foodshop-storage-manifest.tsv"
  generate_manifest "$TEMP_EXTRACT" "$va_extracted_manifest"
  /usr/bin/cmp -s "$va_manifest" "$va_extracted_manifest"
  "$RM" -f -- "$va_extracted_manifest"
  "$RM" -rf -- "$TEMP_EXTRACT"
  TEMP_EXTRACT=
}

create_archive() {
  ca_source_root=$1
  ca_archive=$2
  ca_manifest=$3
  [ -d "$ca_source_root" ] && [ -f "$ca_manifest" ] || return 1
  ca_archive_dir=${ca_archive%/*}
  [ "$ca_archive_dir" != "$ca_archive" ] || ca_archive_dir=.
  "$MKDIR" -p "$ca_archive_dir"
  TEMP_ARCHIVE="$ca_archive.tmp"
  TEMP_SHA="$ca_archive.sha256.tmp"
  [ ! -e "$ca_archive" ] && [ ! -e "$ca_archive.sha256" ] && [ ! -e "$TEMP_ARCHIVE" ] && [ ! -e "$TEMP_SHA" ] || {
    echo "Storage archive path already exists" >&2
    return 1
  }

  "$BSDTAR" -cf "$TEMP_ARCHIVE" -C "$ca_source_root" .
  /bin/chmod 0600 "$TEMP_ARCHIVE"
  "$BSDTAR" -tf "$TEMP_ARCHIVE" >/dev/null
  validate_archive_paths "$TEMP_ARCHIVE"
  ca_hash=$("$SHASUM" -a 256 "$TEMP_ARCHIVE" | /usr/bin/awk '{print $1}')
  printf '%s  %s\n' "$ca_hash" "${ca_archive##*/}" >"$TEMP_SHA"
  /bin/chmod 0600 "$TEMP_SHA"

  /bin/mv "$TEMP_ARCHIVE" "$ca_archive"
  TEMP_ARCHIVE=
  /bin/mv "$TEMP_SHA" "$ca_archive.sha256"
  TEMP_SHA=
  validate_archive "$ca_archive" "$ca_manifest" "$ca_archive.sha256"
}

require_tools
[ "$#" -ge 1 ] || usage
command=$1
shift
case $command in
  manifest)
    [ "$#" -eq 2 ] || usage
    generate_manifest "$1" "$2"
    ;;
  archive)
    [ "$#" -eq 3 ] || usage
    create_archive "$1" "$2" "$3"
    ;;
  validate)
    [ "$#" -eq 2 ] || [ "$#" -eq 3 ] || usage
    validate_archive "$1" "$2" "${3:-}"
    ;;
  *) usage ;;
esac
