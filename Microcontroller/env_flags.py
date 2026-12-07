import os
from pathlib import Path

Import("env")

scan_url = os.environ.get("SCAN_URL", "").strip()
if not scan_url:
    # Fall back to the root .env file when SCAN_URL is not in the environment.
    root_env = Path(env["PROJECT_DIR"]).resolve().parent / ".env"
    if root_env.exists():
        for line in root_env.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            key, val = line.split("=", 1)
            if key.strip() == "SCAN_URL":
                scan_url = val.strip().strip('"').strip("'")
                break

if scan_url:
    env.Append(CPPDEFINES=[("SCAN_URL", env.StringifyMacro(scan_url))])