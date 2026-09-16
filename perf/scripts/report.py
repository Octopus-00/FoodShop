#!/usr/bin/env python3
"""Build machine-readable and concise human reports from one harness run."""

from __future__ import annotations

import argparse
import json
import os
import pathlib
import platform
import subprocess
from typing import Optional

from harness import http_route_deltas, pool_delta, utc_timestamp, write_json


def command_version(command: list[str]) -> str:
    try:
        result = subprocess.run(command, text=True, capture_output=True, check=True)
        return (result.stdout or result.stderr).strip().splitlines()[0]
    except (OSError, subprocess.CalledProcessError, IndexError):
        return "unavailable"


def build_report(observations: list[dict], scenario: str, vus: int, duration: str,
                 k6_summary: Optional[dict] = None) -> dict:
    if len(observations) < 2:
        raise ValueError("at least two observations are required")
    first, last = observations[0]["foodshop"], observations[-1]["foodshop"]
    pool_gauges = [sample["foodshop"]["postgres_pool"] for sample in observations]
    process = [sample["process"] for sample in observations]
    return {
        "metadata": {
            "timestamp": utc_timestamp(),
            "git_sha": command_version(["git", "rev-parse", "HEAD"]),
            "k6_version": command_version(["k6", "version"]),
            "go_version": command_version(["go", "version"]),
            "postgres_version": command_version(["psql", "--version"]),
            "caddy_version": command_version([os.environ.get("CADDY_BIN", "caddy"), "version"]),
            "cpu_count": os.cpu_count(), "host": platform.platform(),
            "scenario": scenario, "vus": vus, "duration": duration,
            "max_conns_effective": max(int(item["max_conns"]) for item in pool_gauges),
        },
        "postgres_pool_delta": pool_delta(first, last),
        "postgres_pool_plateau": {
            key: max(int(item[key]) for item in pool_gauges)
            for key in ("total_conns", "acquired_conns", "idle_conns", "constructing_conns")
        },
        "http_route_deltas": http_route_deltas(first, last),
        "process": {
            "cpu_percent_max": max(item["cpu_percent"] for item in process),
            "rss_kib_max": max(item["rss_kib"] for item in process),
            "open_fds_max": max(item["open_fds"] for item in process),
        },
        "runtime": {
            "goroutines_max": max(sample["foodshop"]["go"]["goroutines"] for sample in observations),
            "heap_alloc_bytes_max": max(sample["foodshop"]["go"]["heap_alloc_bytes"] for sample in observations),
            "heap_inuse_bytes_max": max(sample["foodshop"]["go"]["heap_inuse_bytes"] for sample in observations),
            "gc_cycles_delta": last["go"]["gc_cycles"] - first["go"]["gc_cycles"],
        },
        "postgres_activity_plateau": {
            key: max(int(sample["postgres"][key]) for sample in observations)
            for key in ("total", "active", "idle", "idle_in_transaction", "waiting")
        },
        "k6": k6_summary,
        "interpretation": "Harness observation only; this is not a capacity claim.",
    }


def human_summary(report: dict) -> str:
    metadata, pool, process = report["metadata"], report["postgres_pool_plateau"], report["process"]
    return f"""# FoodShop performance run

- Scenario: `{metadata['scenario']}`
- VUs / duration: `{metadata['vus']}` / `{metadata['duration']}`
- Git: `{metadata['git_sha']}`
- MaxConns effectif: `{metadata['max_conns_effective']}`
- Pool acquired maximum: `{pool['acquired_conns']}`
- CPU process maximum: `{process['cpu_percent_max']}%`
- RSS maximum: `{process['rss_kib_max']} KiB`
- FDs maximum: `{process['open_fds_max']}`

Les percentiles k6 sont la vue client exacte. Les percentiles serveur présents
dans `report.json` sont des estimations bornées par les buckets FoodShop.

Ce run valide le harness et ne constitue pas une affirmation de capacité.
"""


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("run_dir", type=pathlib.Path)
    parser.add_argument("--scenario", required=True)
    parser.add_argument("--vus", type=int, required=True)
    parser.add_argument("--duration", required=True)
    parser.add_argument("--k6-summary", type=pathlib.Path)
    args = parser.parse_args()
    observations = json.loads((args.run_dir / "observations.json").read_text(encoding="utf-8"))
    k6 = json.loads(args.k6_summary.read_text(encoding="utf-8")) if args.k6_summary else None
    report = build_report(observations, args.scenario, args.vus, args.duration, k6)
    write_json(args.run_dir / "report.json", report)
    (args.run_dir / "summary.md").write_text(human_summary(report), encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
