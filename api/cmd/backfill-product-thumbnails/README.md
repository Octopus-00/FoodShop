# Product thumbnail backfill

This command reads Products with a non-null `image_path` and creates only their
missing or invalid `thumb-320` derivative. It is sequential, leaves PostgreSQL
and original image bytes unchanged, and publishes thumbnails atomically through
the existing `ProductImageFamilyStore`.

Both modes require the explicit opt-in and confirmations below. Values are
deployment inputs; no production URL or credential is embedded in the command.

```sh
FOODSHOP_ALLOW_THUMBNAIL_BACKFILL=1 go run ./cmd/backfill-product-thumbnails \
  --dry-run \
  --database-name "$DB_NAME" \
  --storage-root "$STORAGE_ROOT" \
  --report /tmp/product-thumbnail-backfill-dry-run.json
```

Remove `--dry-run` for a real run after reviewing the dry-run report. The report
must be outside `STORAGE_ROOT`. A valid existing thumbnail is skipped; a
decodable but invalid derivative is regenerated. Storage read errors are
reported and are never treated as absence.

Exit code `0` means every inspected Product succeeded. Exit code `1` means an
execution error, cancellation, report failure, or at least one isolated Product
failure; processing continues across isolated Product failures. Exit code `2`
means unsafe or invalid CLI/configuration. Re-running after success is
idempotent: all valid thumbnails are skipped.
