#!/usr/bin/env python3
"""Render and validate immutable FoodShop Nginx release configurations."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path


REPOSITORY_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_TEMPLATE = REPOSITORY_ROOT / "deploy" / "nginx" / "foodshop.conf"
RELEASE_ID_PATTERN = re.compile(r"^[0-9a-f]{40}$")
CURRENT_ROOT = "root /srv/foodshop/client/current;"
REPORT_ONLY_PREFIX = "add_header Content-Security-Policy-Report-Only "
DOCUMENT_POLICY_COUNT = 8


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def validate_release_id(release_id: str) -> None:
    if not RELEASE_ID_PATTERN.fullmatch(release_id):
        raise ValueError("release ID must be a full lowercase 40-character Git SHA")


def load_and_validate_artifacts(release_dir: Path) -> dict:
    browser = release_dir / "browser"
    csp = release_dir / "csp"
    manifest_path = csp / "csp-manifest.json"
    include_path = csp / "csp-enforcement.conf"
    if not browser.is_dir():
        raise ValueError(f"missing browser directory: {browser}")
    if not manifest_path.is_file():
        raise ValueError(f"missing CSP manifest: {manifest_path}")
    if not include_path.is_file():
        raise ValueError(f"missing CSP enforcement include: {include_path}")

    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    if manifest.get("formatVersion") != 1:
        raise ValueError("unsupported CSP manifest format")
    executable = manifest.get("executableScripts", {})
    data_scripts = manifest.get("dataScripts", {})
    if any(
        group.get("kind") not in {"angular-event-replay", "angular-bootstrap"}
        for group in executable.get("groups", [])
    ):
        raise ValueError("CSP manifest contains an unknown executable script kind")
    if any(
        group.get("kind") not in {"json-ld", "angular-state"}
        for group in data_scripts.get("groups", [])
    ):
        raise ValueError("CSP manifest contains an unknown data script kind")
    if manifest.get("eventHandlers") != 0 or manifest.get("styleAttributes") != 0:
        raise ValueError("CSP manifest contains forbidden inline attributes")

    actual_files = []
    for path in sorted(browser.rglob("*.html"), key=lambda item: item.as_posix()):
        content = path.read_bytes()
        actual_files.append(
            {
                "path": path.relative_to(browser).as_posix(),
                "bytes": len(content),
                "sha256": sha256(content),
            }
        )
    expected_files = manifest.get("html", {}).get("files")
    if actual_files != expected_files:
        raise ValueError("CSP manifest HTML file inventory does not match the release")

    fingerprint_source = "".join(
        f"{item['path']}\0{item['bytes']}\0{item['sha256']}\n" for item in actual_files
    ).encode("utf-8")
    fingerprint = sha256(fingerprint_source)
    if fingerprint != manifest.get("html", {}).get("fingerprint"):
        raise ValueError("CSP manifest HTML fingerprint does not match the release")

    expected_include = (
        f'add_header Content-Security-Policy "{manifest.get("policy", "")}" always;\n'
    )
    if include_path.read_text(encoding="utf-8") != expected_include:
        raise ValueError("CSP enforcement include does not match the manifest policy")
    return manifest


def render_configs(
    release_id: str,
    release_dir: Path,
    output_dir: Path,
    template_path: Path = DEFAULT_TEMPLATE,
) -> tuple[Path, Path]:
    validate_release_id(release_id)
    if release_dir.name != release_id:
        raise ValueError("release directory name must match the requested release ID")
    manifest = load_and_validate_artifacts(release_dir)
    source = template_path.read_text(encoding="utf-8")
    if source.count(CURRENT_ROOT) != 1:
        raise ValueError("Nginx template must contain exactly one current frontend root")
    report_only_lines = [
        line for line in source.splitlines() if line.strip().startswith(REPORT_ONLY_PREFIX)
    ]
    if len(report_only_lines) != DOCUMENT_POLICY_COUNT:
        raise ValueError(
            f"Nginx template must contain {DOCUMENT_POLICY_COUNT} document Report-Only headers"
        )

    production_release = Path("/srv/foodshop/client/releases") / release_id
    release_root = f"root {production_release}/browser;"
    enforcement_include = f"include {production_release}/csp/csp-enforcement.conf;"
    marker = (
        f"# Immutable frontend release: {release_id}\n"
        f"# CSP HTML fingerprint: {manifest['html']['fingerprint']}\n"
    )

    report_only = marker + source.replace(CURRENT_ROOT, release_root)
    enforcement = report_only
    for line in report_only_lines:
        indentation = line[: len(line) - len(line.lstrip())]
        enforcement = enforcement.replace(line, f"{indentation}{enforcement_include}", 1)

    output_dir.mkdir(parents=True, exist_ok=True)
    enforcement_path = output_dir / f"foodshop.{release_id}.enforcement.conf"
    report_only_path = output_dir / f"foodshop.{release_id}.report-only.conf"
    enforcement_path.write_text(enforcement, encoding="utf-8")
    report_only_path.write_text(report_only, encoding="utf-8")
    validate_rendered_config(enforcement_path, release_id, manifest, enforcement=True)
    validate_rendered_config(report_only_path, release_id, manifest, enforcement=False)
    return enforcement_path, report_only_path


def validate_rendered_config(
    config_path: Path,
    release_id: str,
    manifest: dict,
    *,
    enforcement: bool,
) -> None:
    validate_release_id(release_id)
    config = config_path.read_text(encoding="utf-8")
    release = f"/srv/foodshop/client/releases/{release_id}"
    expected_root = f"root {release}/browser;"
    expected_include = f"include {release}/csp/csp-enforcement.conf;"
    expected_release = f"# Immutable frontend release: {release_id}"
    expected_fingerprint = f"# CSP HTML fingerprint: {manifest['html']['fingerprint']}"
    if config.count(expected_root) != 1 or CURRENT_ROOT in config:
        raise ValueError("rendered Nginx root is not bound to the requested immutable release")
    if config.count(expected_release) != 1:
        raise ValueError("rendered Nginx config is not bound to the requested release ID")
    if config.count(expected_fingerprint) != 1:
        raise ValueError("rendered Nginx config is not bound to the CSP HTML fingerprint")

    report_only_count = config.count(REPORT_ONLY_PREFIX)
    include_count = config.count(expected_include)
    if enforcement:
        if include_count != DOCUMENT_POLICY_COUNT or report_only_count != 0:
            raise ValueError("enforcement config does not use only the release CSP include")
    elif include_count != 0 or report_only_count != DOCUMENT_POLICY_COUNT:
        raise ValueError("Report-Only rollback config has an unexpected CSP mode")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--release-id", required=True)
    parser.add_argument("--release-dir", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True)
    parser.add_argument("--template", type=Path, default=DEFAULT_TEMPLATE)
    args = parser.parse_args()
    enforcement, report_only = render_configs(
        args.release_id,
        args.release_dir,
        args.output_dir,
        args.template,
    )
    print(enforcement)
    print(report_only)


if __name__ == "__main__":
    main()
