#!/bin/sh

set -eu
umask 077

SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
BACKUP_STORAGE=$(CDPATH= cd -- "$SCRIPT_DIR/.." && /bin/pwd -P)/backup-storage.sh
WORK=$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/foodshop-storage-test.XXXXXX")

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

source_root="$WORK/source"
/bin/mkdir -p "$source_root/products/espace et accent é" "$source_root/invoices" "$source_root/seller"
printf 'image-unicode\n' >"$source_root/products/espace et accent é/produit-東京.png"
printf 'invoice\n' >"$source_root/invoices/facture 1.pdf"
printf 'logo\n' >"$source_root/seller/logo.png"

manifest="$WORK/storage.manifest.tsv"
archive="$WORK/storage.tar"
"$BACKUP_STORAGE" manifest "$source_root" "$manifest"
[ "$(/usr/bin/awk 'END {print NR}' "$manifest")" -eq 3 ] || fail "manifest file count"
LC_ALL=C /usr/bin/sort -c "$manifest" || fail "manifest ordering"
"$BACKUP_STORAGE" archive "$source_root" "$archive" "$manifest"
"$BACKUP_STORAGE" validate "$archive" "$manifest" "$archive.sha256"

# Full restore validation.
full_restore="$WORK/full-restore"
/bin/mkdir "$full_restore"
/usr/bin/bsdtar -xf "$archive" -C "$full_restore"
restored_manifest="$WORK/restored.manifest.tsv"
"$BACKUP_STORAGE" manifest "$full_restore" "$restored_manifest"
/usr/bin/cmp -s "$manifest" "$restored_manifest" || fail "full restore manifest"

# Single-file restore validation.
single_restore="$WORK/single-restore"
/bin/mkdir "$single_restore"
/usr/bin/python3 - "$archive" "$single_restore/restored.png" <<'PY'
import pathlib
import sys
import tarfile
import unicodedata

wanted = "products/espace et accent é/produit-東京.png"
with tarfile.open(sys.argv[1], "r:") as archive:
    matches = [member for member in archive.getmembers()
               if unicodedata.normalize("NFC", member.name.removeprefix("./")) == wanted]
    if len(matches) != 1 or not matches[0].isfile():
        raise SystemExit(1)
    source = archive.extractfile(matches[0])
    if source is None:
        raise SystemExit(1)
    pathlib.Path(sys.argv[2]).write_bytes(source.read())
PY
original_sha=$(/usr/bin/shasum -a 256 "$source_root/products/espace et accent é/produit-東京.png" | /usr/bin/awk '{print $1}')
restored_sha=$(/usr/bin/shasum -a 256 "$single_restore/restored.png" | /usr/bin/awk '{print $1}')
[ "$original_sha" = "$restored_sha" ] || fail "single-file restore SHA"

# Invalid archive.
/bin/cp "$archive" "$WORK/invalid.tar"
/usr/bin/truncate -s 64 "$WORK/invalid.tar"
expect_failure "$BACKUP_STORAGE" validate "$WORK/invalid.tar" "$manifest"

# Invalid archive SHA.
printf '%064d  storage.tar\n' 0 >"$WORK/invalid.sha256"
expect_failure "$BACKUP_STORAGE" validate "$archive" "$manifest" "$WORK/invalid.sha256"

# Traversal member.
/usr/bin/python3 - "$WORK/traversal.tar" <<'PY'
import io
import sys
import tarfile

with tarfile.open(sys.argv[1], "w") as archive:
    info = tarfile.TarInfo("../escape")
    data = b"unsafe"
    info.size = len(data)
    archive.addfile(info, io.BytesIO(data))
PY
expect_failure "$BACKUP_STORAGE" validate "$WORK/traversal.tar" "$manifest"

# Missing, additional and modified content relative to the manifest.
/usr/bin/sed '$d' "$manifest" >"$WORK/missing.manifest.tsv"
expect_failure "$BACKUP_STORAGE" validate "$archive" "$WORK/missing.manifest.tsv"
/bin/cp "$manifest" "$WORK/extra.manifest.tsv"
printf 'foreign.txt\t1\t%064d\n' 0 >>"$WORK/extra.manifest.tsv"
expect_failure "$BACKUP_STORAGE" validate "$archive" "$WORK/extra.manifest.tsv"
printf 'changed\n' >"$source_root/seller/logo.png"
expect_failure "$BACKUP_STORAGE" archive "$source_root" "$WORK/changed.tar" "$manifest"

echo "PASS backup-storage-test"
