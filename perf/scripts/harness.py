#!/usr/bin/env python3
"""Shared, dependency-free helpers for the isolated FoodShop performance harness."""

from __future__ import annotations

import base64
import dataclasses
import datetime as dt
import hashlib
import json
import os
import pathlib
import re
import subprocess
import urllib.request
from typing import Any, Dict, Iterable, List, Mapping, Optional

ROOT = pathlib.Path(__file__).resolve().parents[2]
PERF_ROOT = ROOT / "perf"
RUNTIME_ROOT = PERF_ROOT / "runtime"
RESULTS_ROOT = PERF_ROOT / "results"
MIGRATIONS_ROOT = ROOT / "api" / "migrations"

SAFE_DB_RE = re.compile(r"^foodshop_perf(?:_[a-z0-9]+)?$")
LOOPBACK_HOSTS = {"127.0.0.1", "::1", "localhost"}
POOL_COUNTERS = (
    "acquire_count",
    "acquire_duration_nanoseconds",
    "empty_acquire_count",
    "canceled_acquire_count",
    "new_conns_count",
)


@dataclasses.dataclass(frozen=True)
class PerfConfig:
    db_host: str
    db_port: str
    db_user: str
    db_password: str
    db_name: str
    db_admin_db: str
    allow_reset: str
    storage_root: pathlib.Path
    private_api_url: str
    session_file: pathlib.Path

    @classmethod
    def from_env(cls, env: Mapping[str, str] = os.environ) -> "PerfConfig":
        required = ("PERF_DB_USER", "PERF_DB_PASSWORD")
        missing = [name for name in required if not env.get(name)]
        if missing:
            raise ValueError("missing environment variables: " + ", ".join(missing))
        session_path = pathlib.Path(env.get("PERF_SESSION_FILE", "perf/runtime/sessions.json"))
        if not session_path.is_absolute():
            session_path = ROOT / session_path
        return cls(
            db_host=env.get("PERF_DB_HOST", "127.0.0.1"),
            db_port=env.get("PERF_DB_PORT", "5432"),
            db_user=env["PERF_DB_USER"],
            db_password=env["PERF_DB_PASSWORD"],
            db_name=env.get("PERF_DB_NAME", "foodshop_perf"),
            db_admin_db=env.get("PERF_DB_ADMIN_DB", "postgres"),
            allow_reset=env.get("PERF_ALLOW_RESET", ""),
            storage_root=pathlib.Path(env.get("PERF_STORAGE_ROOT", "/private/tmp/foodshop-perf-storage")),
            private_api_url=env.get("PRIVATE_API_URL", "http://127.0.0.1:8080").rstrip("/"),
            session_file=session_path,
        )

    def assert_destructive_reset_safe(self) -> None:
        if self.db_host not in LOOPBACK_HOSTS:
            raise ValueError("performance reset requires a loopback PostgreSQL host")
        if not SAFE_DB_RE.fullmatch(self.db_name):
            raise ValueError("performance database name must match foodshop_perf[_suffix]")
        if self.allow_reset != self.db_name:
            raise ValueError("PERF_ALLOW_RESET must exactly equal PERF_DB_NAME")
        resolved = self.storage_root.expanduser().resolve()
        if "foodshop-perf" not in str(resolved).lower() or resolved in {ROOT, ROOT.parent, pathlib.Path("/")}:
            raise ValueError("PERF_STORAGE_ROOT must be a dedicated foodshop-perf path")

    def db_env(self) -> Dict[str, str]:
        result = dict(os.environ)
        result.update(
            DB_HOST=self.db_host,
            DB_PORT=self.db_port,
            DB_USER=self.db_user,
            DB_PASSWORD=self.db_password,
            DB_NAME=self.db_name,
            DB_SSLMODE="disable",
            PGPASSWORD=self.db_password,
            STORAGE_ROOT=str(self.storage_root),
        )
        return result

    def psql_args(self, database: Optional[str] = None) -> List[str]:
        return [
            "psql", "-X", "-v", "ON_ERROR_STOP=1", "-q",
            "-h", self.db_host, "-p", self.db_port, "-U", self.db_user,
            "-d", database or self.db_name,
        ]


def latest_migration() -> int:
    versions = []
    for path in MIGRATIONS_ROOT.glob("[0-9][0-9][0-9]_*.sql"):
        versions.append(int(path.name[:3]))
    if not versions:
        raise ValueError("no migrations found")
    return max(versions)


def run(command: List[str], *, cwd: pathlib.Path = ROOT, env: Optional[Mapping[str, str]] = None,
        input_text: Optional[str] = None, capture: bool = False) -> subprocess.CompletedProcess:
    return subprocess.run(
        command, cwd=str(cwd), env=dict(env) if env is not None else None,
        input=input_text, text=True, check=True, capture_output=capture,
    )


def deterministic_session(index: int) -> Dict[str, str]:
    def token(kind: str) -> tuple[str, str]:
        raw = hashlib.sha256(f"foodshop-perf-{kind}-{index:04d}".encode()).digest()
        clear = base64.urlsafe_b64encode(raw).rstrip(b"=").decode()
        digest = hashlib.sha256(raw).hexdigest()
        return clear, digest

    session, session_hash = token("session")
    csrf, csrf_hash = token("csrf")
    return {"session": session, "session_hash": session_hash, "csrf": csrf, "csrf_hash": csrf_hash}


def load_runtime_metrics(url: str, timeout: float = 3.0) -> Dict[str, Any]:
    request = urllib.request.Request(url.rstrip("/") + "/metrics/runtime", headers={"Accept": "application/json"})
    with urllib.request.urlopen(request, timeout=timeout) as response:
        if response.status != 200:
            raise ValueError(f"metrics status {response.status}")
        return json.load(response)


def pool_delta(before: Mapping[str, Any], after: Mapping[str, Any]) -> Dict[str, Optional[float]]:
    first = before["postgres_pool"]
    last = after["postgres_pool"]
    result: Dict[str, Optional[float]] = {}
    for key in POOL_COUNTERS:
        delta = int(last[key]) - int(first[key])
        if delta < 0:
            raise ValueError(f"pool counter decreased: {key}")
        result["delta_" + key] = delta
    acquisitions = int(result["delta_acquire_count"] or 0)
    result["mean_acquire_duration_nanoseconds"] = (
        float(result["delta_acquire_duration_nanoseconds"] or 0) / acquisitions
        if acquisitions else None
    )
    return result


def bucket_percentile(buckets: Iterable[Mapping[str, Any]], percentile: float) -> Optional[int]:
    values = list(buckets)
    if not 0 < percentile <= 1 or not values:
        raise ValueError("invalid percentile input")
    total = int(values[-1]["requests"])
    if total == 0:
        return None
    target = total * percentile
    for bucket in values:
        if int(bucket["requests"]) >= target:
            upper = bucket.get("upper_bound_nanoseconds")
            return None if upper is None else int(upper)
    return None


def http_route_deltas(before: Mapping[str, Any], after: Mapping[str, Any]) -> List[Dict[str, Any]]:
    def keyed(snapshot: Mapping[str, Any]) -> Dict[tuple[str, str], Mapping[str, Any]]:
        return {(route["method"], route["pattern"]): route for route in snapshot["http"]["routes"]}

    first, last = keyed(before), keyed(after)
    output = []
    for key, route in sorted(last.items()):
        previous = first.get(key, {})
        requests = int(route["requests"]) - int(previous.get("requests", 0))
        if requests <= 0:
            continue
        previous_buckets = {
            bucket.get("upper_bound_nanoseconds"): int(bucket["requests"])
            for bucket in previous.get("duration_buckets", [])
        }
        interval_buckets = []
        for bucket in route["duration_buckets"]:
            upper = bucket.get("upper_bound_nanoseconds")
            count = int(bucket["requests"]) - previous_buckets.get(upper, 0)
            if count < 0:
                raise ValueError(f"HTTP duration bucket decreased: {key}")
            interval_buckets.append({"upper_bound_nanoseconds": upper, "requests": count})
        output.append({
            "method": key[0], "pattern": key[1], "requests": requests,
            "response_bytes": int(route["response_bytes"]) - int(previous.get("response_bytes", 0)),
            "server_bucket_p50_ns": bucket_percentile(interval_buckets, 0.50),
            "server_bucket_p95_ns": bucket_percentile(interval_buckets, 0.95),
            "server_bucket_p99_ns": bucket_percentile(interval_buckets, 0.99),
        })
    return output


def utc_timestamp() -> str:
    return dt.datetime.now(dt.timezone.utc).isoformat().replace("+00:00", "Z")


def write_json(path: pathlib.Path, value: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    temporary.replace(path)
