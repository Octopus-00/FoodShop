#!/usr/bin/env python3
"""Minimal BSD-stat compatibility for backup size and permission checks."""

import pathlib
import stat
import sys


def main() -> int:
    if len(sys.argv) != 4 or sys.argv[1] != "-f" or sys.argv[2] not in {"%z", "%Lp"}:
        print("usage: stat-portable.py -f {%z|%Lp} PATH", file=sys.stderr)
        return 64
    value = pathlib.Path(sys.argv[3]).stat()
    if sys.argv[2] == "%z":
        print(value.st_size)
    else:
        print(f"{stat.S_IMODE(value.st_mode):o}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
