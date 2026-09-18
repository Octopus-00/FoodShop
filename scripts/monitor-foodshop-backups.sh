#!/bin/sh

FOODSHOP_MONITOR_SCRIPT_DIR=$(CDPATH= cd -- "$(/usr/bin/dirname -- "$0")" && /bin/pwd -P)
export FOODSHOP_MONITOR_SCRIPT_DIR
exec /usr/bin/python3 - "$@" <<'PY'
import datetime
import hashlib
import json
import os
import pathlib
import re
import signal
import subprocess
import sys
import tempfile

FORMAT_VERSION = 1
MAX_LOG_BYTES = 1024 * 1024
MAX_LOG_GENERATIONS = 5
REMINDER_SECONDS = 24 * 60 * 60
EXPECTED_EXIT = {"HEALTHY": 0, "WARNING": 1, "CRITICAL": 2}
APPLE_SCRIPT = """on run argv
display notification (item 2 of argv) with title (item 1 of argv)
end run
"""


def fail_usage():
    print(f"Usage: {sys.argv[0]} [--dry-run | --test-notification]", file=sys.stderr)
    raise SystemExit(64)


arguments = sys.argv[1:]
if len(arguments) > 1 or (arguments and arguments[0] not in {"--dry-run", "--test-notification"}):
    fail_usage()
mode = arguments[0] if arguments else "run"

home = pathlib.Path(os.environ.get("HOME", ""))
script_dir = pathlib.Path(os.environ["FOODSHOP_MONITOR_SCRIPT_DIR"])
backup_root = pathlib.Path(os.environ.get(
    "FOODSHOP_BACKUP_ROOT", str(home / "Library/Application Support/FoodShop/backups")
))
monitor_dir = backup_root / "monitoring"
state_path = monitor_dir / "state.json"
lock_dir = monitor_dir / ".monitor.lock"
log_path = backup_root / "logs/foodshop-monitor.log"
testing = os.environ.get("FOODSHOP_TESTING") == "1"


def testing_override(name, default):
    if testing and os.environ.get(name):
        return os.environ[name]
    return default


check_script = testing_override("FOODSHOP_MONITOR_CHECK_SCRIPT", str(script_dir / "check-foodshop-backup.sh"))
launchctl = testing_override("FOODSHOP_MONITOR_LAUNCHCTL", "/bin/launchctl")
osascript = testing_override("FOODSHOP_MONITOR_OSASCRIPT", "/usr/bin/osascript")
now_epoch = int(testing_override("FOODSHOP_MONITOR_NOW_EPOCH", str(int(datetime.datetime.now().timestamp()))))


def iso_time(epoch):
    return datetime.datetime.fromtimestamp(epoch, datetime.timezone.utc).isoformat().replace("+00:00", "Z")


def safe_unlink(path):
    try:
        path.unlink()
    except FileNotFoundError:
        pass


def cleanup_lock(*_args):
    if lock_dir.is_dir():
        safe_unlink(lock_dir / "pid")
        try:
            lock_dir.rmdir()
        except OSError:
            pass


def prepare_runtime():
    backup_root.mkdir(parents=True, exist_ok=True)
    (backup_root / "logs").mkdir(parents=True, exist_ok=True)
    monitor_dir.mkdir(parents=True, exist_ok=True)
    os.chmod(backup_root, 0o700)
    os.chmod(backup_root / "logs", 0o700)
    os.chmod(monitor_dir, 0o700)


def acquire_lock():
    try:
        lock_dir.mkdir(mode=0o700)
    except FileExistsError:
        print(json.dumps({"status": "INFO", "decision": "MONITOR_ALREADY_RUNNING"}, sort_keys=True))
        raise SystemExit(75)
    pid_path = lock_dir / "pid"
    pid_path.write_text(f"{os.getpid()}\n", encoding="ascii")
    os.chmod(pid_path, 0o600)


def rotate_log():
    if not log_path.exists() or log_path.stat().st_size < MAX_LOG_BYTES:
        return
    safe_unlink(pathlib.Path(f"{log_path}.{MAX_LOG_GENERATIONS}"))
    for generation in range(MAX_LOG_GENERATIONS - 1, 0, -1):
        source = pathlib.Path(f"{log_path}.{generation}")
        if source.exists():
            os.replace(source, pathlib.Path(f"{log_path}.{generation + 1}"))
    os.replace(log_path, pathlib.Path(f"{log_path}.1"))


def log(event, **fields):
    rotate_log()
    values = [iso_time(now_epoch), event]
    for key in sorted(fields):
        value = str(fields[key]).replace("\n", " ").replace("\r", " ")
        values.append(f"{key}={value}")
    with log_path.open("a", encoding="utf-8") as stream:
        stream.write(" ".join(values) + "\n")
    os.chmod(log_path, 0o600)


def run_check():
    try:
        completed = subprocess.run(
            [check_script, "--json"], capture_output=True, text=True, timeout=300, check=False
        )
    except (OSError, subprocess.TimeoutExpired):
        return None, None, "check_execution_failed"
    if completed.returncode not in (0, 1, 2):
        return None, completed.returncode, "check_unexpected_exit"
    try:
        document = json.loads(completed.stdout)
    except (TypeError, json.JSONDecodeError):
        return None, completed.returncode, "check_invalid_json"
    status = document.get("status")
    reasons = document.get("reasons")
    backup = document.get("backup")
    restore = document.get("restore")
    safe_reasons = isinstance(reasons, list) and all(
        isinstance(reason, str)
        and re.fullmatch(r"[a-z0-9_]+", reason)
        and not re.search(r"password|secret|token|pgpass|database_url|dsn", reason)
        for reason in reasons
    )
    backup_set = backup.get("set_id") if isinstance(backup, dict) else None
    restore_set = restore.get("set_id") if isinstance(restore, dict) else None
    restore_run = restore.get("run_id") if isinstance(restore, dict) else None
    safe_identifiers = (
        (backup_set is None or (isinstance(backup_set, str) and re.fullmatch(r"foodshop-[0-9]{8}-[0-9]{6}", backup_set)))
        and (restore_set is None or (isinstance(restore_set, str) and re.fullmatch(r"foodshop-[0-9]{8}-[0-9]{6}", restore_set)))
        and (restore_run is None or (isinstance(restore_run, str) and re.fullmatch(r"foodshop-restore-[0-9]{8}-[0-9]{6}-[0-9]+", restore_run)))
    )
    if (
        document.get("format_version") != 1
        or status not in EXPECTED_EXIT
        or document.get("exit_code") != completed.returncode
        or EXPECTED_EXIT[status] != completed.returncode
        or not safe_reasons
        or not safe_identifiers
        or not isinstance(backup, dict)
        or not isinstance(restore, dict)
    ):
        return None, completed.returncode, "check_contract_mismatch"
    return document, completed.returncode, None


def inspect_scheduler(label, code_prefix):
    target = f"gui/{os.getuid()}/{label}"
    try:
        completed = subprocess.run(
            [launchctl, "print", target], capture_output=True, text=True, timeout=10, check=False
        )
    except (OSError, subprocess.TimeoutExpired):
        return {"label": label, "loaded": False, "last_exit": None}, [f"{code_prefix}_scheduler_unreadable"]
    if completed.returncode != 0:
        return {"label": label, "loaded": False, "last_exit": None}, [f"{code_prefix}_scheduler_missing"]
    last_exit = None
    for raw_line in completed.stdout.splitlines():
        line = raw_line.strip()
        if line.startswith("last exit code ="):
            value = line.split("=", 1)[1].strip()
            if value.isdigit() or (value.startswith("-") and value[1:].isdigit()):
                last_exit = int(value)
            break
    if last_exit is None:
        return {"label": label, "loaded": True, "last_exit": None}, [f"{code_prefix}_scheduler_unreadable"]
    reasons = [] if last_exit == 0 else [f"{code_prefix}_scheduler_failed"]
    return {"label": label, "loaded": True, "last_exit": last_exit}, reasons


def inspect_backup_lock():
    backup_lock = backup_root / ".foodshop-backup.lock"
    if not backup_lock.exists():
        return "ABSENT", []
    pid_path = backup_lock / "pid"
    try:
        value = pid_path.read_text(encoding="ascii").strip()
        pid = int(value)
        if pid <= 0:
            raise ValueError
    except (OSError, UnicodeError, ValueError):
        return "INVALID", ["backup_lock_invalid"]
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return "STALE", ["backup_lock_stale"]
    except PermissionError:
        return "ACTIVE", []
    return "ACTIVE", []


def fingerprint(status, reasons, check, schedulers):
    payload = {
        "format_version": FORMAT_VERSION,
        "status": status,
        "reasons": sorted(set(reasons)),
        "backup_set_id": check.get("backup", {}).get("set_id") if check else None,
        "restore_set_id": check.get("restore", {}).get("set_id") if check else None,
        "restore_run_id": check.get("restore", {}).get("run_id") if check else None,
        "restore_error_code": check.get("restore", {}).get("error_code") if check else None,
        "schedulers": [
            {"label": item["label"], "loaded": item["loaded"], "last_exit": item["last_exit"]}
            for item in sorted(schedulers, key=lambda entry: entry["label"])
        ],
    }
    canonical = json.dumps(payload, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


def read_state():
    if not state_path.exists():
        return None, None
    try:
        state = json.loads(state_path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError):
        return None, "state_corrupt"
    if state.get("format_version") != FORMAT_VERSION:
        return None, "state_version_unknown"
    required = {"current_status", "current_fingerprint", "last_notification_status"}
    if not required.issubset(state):
        return None, "state_corrupt"
    return state, None


def write_state(state):
    descriptor, temporary_name = tempfile.mkstemp(prefix=".state.json.tmp.", dir=monitor_dir)
    temporary = pathlib.Path(temporary_name)
    try:
        os.fchmod(descriptor, 0o600)
        with os.fdopen(descriptor, "w", encoding="utf-8") as stream:
            json.dump(state, stream, ensure_ascii=False, indent=2, sort_keys=True)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, state_path)
        os.chmod(state_path, 0o600)
    finally:
        safe_unlink(temporary)


def compact_reasons(reasons):
    if not reasons:
        return "aucune anomalie"
    shown = reasons[:3]
    summary = ", ".join(shown)
    if len(reasons) > len(shown):
        summary += f" (+{len(reasons) - len(shown)})"
    return summary


def notification_payload(kind, status, reasons):
    if kind == "RECOVERY":
        return "FoodShop backups — Rétabli", "FoodShop backups are healthy again. Diagnostic: ./scripts/check-foodshop-backup.sh"
    title = f"FoodShop backups — {status}"
    message = f"{compact_reasons(reasons)}. Diagnostic: ./scripts/check-foodshop-backup.sh"
    return title, message


def notify(title, message):
    try:
        completed = subprocess.run(
            [osascript, "-", title, message], input=APPLE_SCRIPT, capture_output=True,
            text=True, timeout=15, check=False,
        )
    except (OSError, subprocess.TimeoutExpired):
        return False
    return completed.returncode == 0


def decide(previous, status, current_fingerprint):
    if previous is None:
        if status == "HEALTHY":
            return "INITIALIZE_SILENT", None
        return "INITIAL_INCIDENT", "INCIDENT"
    pending = previous.get("pending_notification")
    if pending and previous.get("current_fingerprint") == current_fingerprint:
        return f"RETRY_{pending}", pending
    previous_status = previous.get("current_status")
    previous_fingerprint = previous.get("current_fingerprint")
    if status == "HEALTHY" and previous_status in {"WARNING", "CRITICAL"}:
        return "RECOVERY", "RECOVERY"
    if status != "HEALTHY" and previous_fingerprint != current_fingerprint:
        return "INCIDENT_CHANGED", "INCIDENT"
    if status == "CRITICAL" and previous_fingerprint == current_fingerprint:
        last_notified = previous.get("last_notified_epoch")
        if isinstance(last_notified, int) and now_epoch - last_notified >= REMINDER_SECONDS:
            return "CRITICAL_REMINDER", "INCIDENT"
    return "NO_CHANGE", None


def state_for(previous, status, current_fingerprint, reasons, decision, notification_kind):
    same_fingerprint = previous is not None and previous.get("current_fingerprint") == current_fingerprint
    state = {
        "format_version": FORMAT_VERSION,
        "current_status": status,
        "current_fingerprint": current_fingerprint,
        "reasons": reasons,
        "first_seen_at": previous.get("first_seen_at") if same_fingerprint else iso_time(now_epoch),
        "last_checked_at": iso_time(now_epoch),
        "last_notified_at": previous.get("last_notified_at") if previous else None,
        "last_notified_epoch": previous.get("last_notified_epoch") if previous else None,
        "last_notification_status": previous.get("last_notification_status", "NONE") if previous else "NONE",
        "last_recovery_at": previous.get("last_recovery_at") if previous else None,
        "pending_notification": None,
        "last_decision": decision,
    }
    if notification_kind:
        state["pending_notification"] = notification_kind
    return state


def result_line(status, decision, reasons, current_fingerprint):
    return json.dumps({
        "status": status,
        "decision": decision,
        "fingerprint": current_fingerprint,
        "reasons": reasons,
    }, ensure_ascii=False, sort_keys=True)


if mode == "--test-notification":
    title = testing_override("FOODSHOP_MONITOR_TEST_TITLE", "FoodShop backups — Test")
    message = testing_override(
        "FOODSHOP_MONITOR_TEST_MESSAGE",
        "Notification Center opérationnel. Aucun état de monitoring n’a été modifié.",
    )
    if notify(title, message):
        print("TEST_NOTIFICATION_SENT")
        raise SystemExit(0)
    print("TEST_NOTIFICATION_FAILED", file=sys.stderr)
    raise SystemExit(70)

if mode == "run":
    prepare_runtime()
    acquire_lock()
    signal.signal(signal.SIGHUP, lambda signum, frame: (cleanup_lock(), sys.exit(129)))
    signal.signal(signal.SIGINT, lambda signum, frame: (cleanup_lock(), sys.exit(130)))
    signal.signal(signal.SIGTERM, lambda signum, frame: (cleanup_lock(), sys.exit(143)))

try:
    check, check_exit, internal_error = run_check()
    schedulers = []
    scheduler_reasons = []
    for label, prefix in (
        ("com.foodshop.postgres-backup", "backup"),
        ("com.foodshop.restore-test", "restore"),
    ):
        scheduler, reasons = inspect_scheduler(label, prefix)
        schedulers.append(scheduler)
        scheduler_reasons.extend(reasons)
    lock_status, lock_reasons = inspect_backup_lock()

    if lock_status == "ACTIVE":
        output = json.dumps({"status": "INFO", "decision": "DEFER_ACTIVE_BACKUP_LOCK"}, sort_keys=True)
        print(output)
        if mode == "run":
            log("DEFER", reason="active_backup_lock")
        raise SystemExit(0)

    if internal_error:
        status = "CRITICAL"
        reasons = [internal_error]
        check = None
        result_exit = 70
    else:
        status = check["status"]
        reasons = list(check["reasons"])
        reasons.extend(scheduler_reasons)
        reasons.extend(lock_reasons)
        reasons = sorted(set(reasons))
        if scheduler_reasons or lock_reasons:
            status = "CRITICAL"
        result_exit = EXPECTED_EXIT[status]

    current_fingerprint = fingerprint(status, reasons, check, schedulers)
    previous, state_error = read_state()
    if state_error:
        status = "CRITICAL"
        reasons = sorted(set(reasons + [state_error]))
        current_fingerprint = fingerprint(status, reasons, check, schedulers)
        decision = "INTERNAL_ERROR"
        print(result_line(status, decision, reasons, current_fingerprint))
        if mode == "run":
            log("INTERNAL_ERROR", reason=state_error, fingerprint=current_fingerprint)
        raise SystemExit(70)

    decision, notification_kind = decide(previous, status, current_fingerprint)
    print(result_line(status, decision, reasons, current_fingerprint))
    if mode == "--dry-run":
        raise SystemExit(result_exit)

    state = state_for(previous, status, current_fingerprint, reasons, decision, notification_kind)
    delivery_failed = False
    if notification_kind:
        title, message = notification_payload(notification_kind, status, reasons)
        if notify(title, message):
            state["last_notified_at"] = iso_time(now_epoch)
            state["last_notified_epoch"] = now_epoch
            state["last_notification_status"] = "SUCCESS"
            state["pending_notification"] = None
            if notification_kind == "RECOVERY":
                state["last_recovery_at"] = iso_time(now_epoch)
            log("NOTIFIED", decision=decision, status=status, fingerprint=current_fingerprint)
        else:
            state["last_notification_status"] = "FAIL"
            state["pending_notification"] = notification_kind
            delivery_failed = True
            log("NOTIFICATION_FAILURE", decision=decision, status=status, fingerprint=current_fingerprint)
    else:
        log("CHECKED", decision=decision, status=status, fingerprint=current_fingerprint)
    write_state(state)
    raise SystemExit(70 if delivery_failed else result_exit)
finally:
    if mode == "run":
        cleanup_lock()
PY
