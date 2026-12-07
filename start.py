#!/usr/bin/env python3
import os
import re
import signal
import subprocess
import sys
import time
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent
ENV_FILE = ROOT_DIR / ".env"
FW_DIR = ROOT_DIR / "Microcontroller"
LOG_FILE = Path("/tmp/pinggy_tunnel.log")

URL_PATTERN = re.compile(
    r"https://(?!dashboard\.pinggy\.io)[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*(?:\.pinggy-free\.link|\.free\.pinggy\.net|\.pinggy\.link|\.a\.pinggy\.io)"
)


def update_env_scan_url(env_path: Path, scan_url: str, create_if_missing: bool = False) -> None:
    if not env_path.exists() and not create_if_missing:
        return

    lines: list[str] = []
    if env_path.exists():
        lines = env_path.read_text(encoding="utf-8").splitlines()

    new_line = f"SCAN_URL={scan_url}"
    updated = False
    result_lines: list[str] = []

    for line in lines:
        if line.startswith("SCAN_URL="):
            result_lines.append(new_line)
            updated = True
        else:
            result_lines.append(line)

    if not updated:
        result_lines.append(new_line)

    env_path.write_text("\n".join(result_lines) + "\n", encoding="utf-8")


def wait_for_pinggy_url(log_path: Path, timeout_sec: int = 30) -> str:
    # Poll the tunnel log until a public Pinggy URL appears.
    deadline = time.monotonic() + timeout_sec
    while time.monotonic() < deadline:
        if log_path.exists():
            content = log_path.read_text(encoding="utf-8", errors="ignore")
            match = URL_PATTERN.search(content)
            if match:
                return match.group(0)
        time.sleep(1)
    raise RuntimeError(f"Не вдалося отримати URL Pinggy за {timeout_sec} с.")


def main() -> int:
    local_port = sys.argv[1] if len(sys.argv) > 1 else "8080"
    LOG_FILE.write_text("", encoding="utf-8")

    print("1/4 Піднімаю Docker-стек...")
    subprocess.run(["docker", "compose", "up", "-d", "--build"], cwd=ROOT_DIR, check=True)

    print(f"2/4 Запускаю тунель Pinggy (-4, порт 443) на localhost:{local_port}...")
    log_handle = LOG_FILE.open("w", encoding="utf-8")
    ssh_proc = subprocess.Popen(
        [
            "ssh",
            "-4",
            "-p", "443",
            "-o", "StrictHostKeyChecking=no",
            "-o", "ServerAliveInterval=30",
            "-R", f"80:localhost:{local_port}",
            "free.pinggy.io",
        ],
        stdout=log_handle,
        stderr=subprocess.STDOUT,
    )

    stopped = False

    def cleanup(_signum=None, _frame=None) -> None:
        # Stop the SSH tunnel process and close the log handle once.
        nonlocal stopped
        if stopped:
            return
        stopped = True
        print("\nЗупиняю тунель Pinggy...")
        if ssh_proc.poll() is None:
            ssh_proc.terminate()
            try:
                ssh_proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                ssh_proc.kill()
        if not log_handle.closed:
            log_handle.close()

    signal.signal(signal.SIGINT, cleanup)
    signal.signal(signal.SIGTERM, cleanup)

    try:
        base_url = wait_for_pinggy_url(LOG_FILE, timeout_sec=30)
        scan_url = f"{base_url}/api/v1/scan"

        print(f"3/4 Оновлюю {ENV_FILE} -> {scan_url}")
        update_env_scan_url(ENV_FILE, scan_url, create_if_missing=True)

        # Pass SCAN_URL directly to PlatformIO for the current build.
        env = os.environ.copy()
        env["SCAN_URL"] = scan_url

        print("4/4 Збираю прошивку через PlatformIO...")
        subprocess.run(["pio", "run"], cwd=FW_DIR, env=env, check=True)

        print("Готово! Можна запускати симуляцію Wokwi. Натисни Ctrl+C для виходу.")
        while ssh_proc.poll() is None:
            time.sleep(1)
    finally:
        cleanup()

    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Exception as exc:
        print(f"Помилка: {exc}", file=sys.stderr)
        if LOG_FILE.exists():
            print("--- Лог Pinggy ---", file=sys.stderr)
            print(LOG_FILE.read_text(encoding="utf-8", errors="ignore"), file=sys.stderr)
        sys.exit(1)