#!/usr/bin/env python3
"""Minimal shasum -a 256 replacement used by the portable backup scripts."""

import hashlib
import pathlib
import sys


def main() -> int:
    args = sys.argv[1:]
    if len(args) == 3 and args[:2] == ["-a", "256"]:
        path = pathlib.Path(args[2])
    elif len(args) == 1:
        path = pathlib.Path(args[0])
    else:
        print("usage: shasum-portable.py [-a 256] FILE", file=sys.stderr)
        return 64
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    print(f"{digest.hexdigest()}  {path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
