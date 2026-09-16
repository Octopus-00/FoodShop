#!/usr/bin/env python3
"""Collect private FoodShop, PostgreSQL and macOS process observations."""

from __future__ import annotations

import argparse
import json
import os
import pathlib
import subprocess
import time
import urllib.request

from harness import PerfConfig, load_runtime_metrics, run, utc_timestamp, write_json


def process_snapshot(pid: int) -> dict:
    ps = subprocess.run(["ps", "-o", "%cpu=,rss=", "-p", str(pid)], text=True, capture_output=True, check=True)
    fields = ps.stdout.strip().split()
    if len(fields) != 2:
        raise ValueError("unable to parse ps output")
    lsof = subprocess.run(["lsof", "-n", "-P", "-p", str(pid)], text=True, capture_output=True, check=True)
    return {"cpu_percent": float(fields[0]), "rss_kib": int(fields[1]), "open_fds": max(0, len(lsof.stdout.splitlines()) - 1)}


def postgres_snapshot(config: PerfConfig) -> dict:
    sql = """SELECT json_build_object(
      'total',COUNT(*),
      'active',COUNT(*) FILTER (WHERE state='active'),
      'idle',COUNT(*) FILTER (WHERE state='idle'),
      'idle_in_transaction',COUNT(*) FILTER (WHERE state LIKE 'idle in transaction%'),
      'waiting',COUNT(*) FILTER (WHERE wait_event_type IS NOT NULL)
    )::text FROM pg_stat_activity WHERE datname=current_database();"""
    completed = run(config.psql_args() + ["-At", "-c", sql], env=config.db_env(), capture=True)
    return json.loads(completed.stdout.strip())


def download(url: str, destination: pathlib.Path, timeout: float) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    with urllib.request.urlopen(url, timeout=timeout) as response:
        destination.write_bytes(response.read())


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--pid", type=int, required=True, help="FoodShop Go server PID")
    parser.add_argument("--duration", type=int, default=15)
    parser.add_argument("--interval", type=float, default=1.0)
    parser.add_argument("--output", type=pathlib.Path, required=True)
    parser.add_argument("--cpu-profile-seconds", type=int, default=0)
    parser.add_argument("--heap-profile", action="store_true")
    args = parser.parse_args()
    if args.duration < 1 or args.duration > 86400 or args.interval < 0.2:
        raise SystemExit("invalid collection window")
    if args.cpu_profile_seconds < 0 or args.cpu_profile_seconds > 60:
        raise SystemExit("CPU profile must be an explicit 1-60 second capture")

    config = PerfConfig.from_env()
    args.output.mkdir(parents=True, exist_ok=True)
    observations = []
    deadline = time.monotonic() + args.duration
    while True:
        observations.append({
            "timestamp": utc_timestamp(),
            "foodshop": load_runtime_metrics(config.private_api_url),
            "process": process_snapshot(args.pid),
            "postgres": postgres_snapshot(config),
        })
        if time.monotonic() >= deadline:
            break
        time.sleep(args.interval)
    write_json(args.output / "observations.json", observations)

    if args.cpu_profile_seconds:
        download(
            f"{config.private_api_url}/debug/pprof/profile?seconds={args.cpu_profile_seconds}",
            args.output / "cpu.pprof", args.cpu_profile_seconds + 5,
        )
    if args.heap_profile:
        download(f"{config.private_api_url}/debug/pprof/heap", args.output / "heap.pprof", 10)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
