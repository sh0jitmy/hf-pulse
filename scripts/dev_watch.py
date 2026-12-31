#!/usr/bin/env python3
# Copyright 2026 hf-pulse Contributors
# Licensed under the Apache License, Version 2.0 (the "License");
#
# Author: sh0jitmy
"""
Lightweight Zero-Dependency Dev Auto-Reloader for hf-pulse.
- HTML templates, CSS, and JS in internal/web/ reload immediately without rebuild
  via HF_PULSE_WEB_DEV_DIR=internal/web.
- Changes to any .go file trigger an automatic rebuild of ./cmd/api and server restart.
"""

import os
import signal
import subprocess
import sys
import time

WATCH_DIRS = ["cmd", "internal", "api"]
POLL_INTERVAL_SEC = 0.6
BIN_PATH = os.path.join("bin", "api")


def scan_go_mtimes():
    mtimes = {}
    for root_dir in WATCH_DIRS:
        if not os.path.isdir(root_dir):
            continue
        for dirpath, _, filenames in os.walk(root_dir):
            for fname in filenames:
                if not fname.endswith(".go"):
                    continue
                fpath = os.path.join(dirpath, fname)
                try:
                    mtimes[fpath] = os.path.getmtime(fpath)
                except OSError:
                    pass
    return mtimes


def build_api():
    print("\n==> [dev] Building ./cmd/api ...", flush=True)
    env = os.environ.copy()
    env.setdefault("GOTOOLCHAIN", "auto")
    env["CGO_ENABLED"] = "0"
    os.makedirs("bin", exist_ok=True)
    res = subprocess.run(["go", "build", "-o", BIN_PATH, "./cmd/api"], env=env)
    return res.returncode == 0


def start_api():
    env = os.environ.copy()
    env.setdefault("HF_PULSE_LISTEN_ADDR", "127.0.0.1:8080")
    env.setdefault("HF_PULSE_DB_PATH", "hf_pulse_dev.db")
    env["HF_PULSE_WEB_DEV_DIR"] = os.path.join("internal", "web")
    addr = env["HF_PULSE_LISTEN_ADDR"]
    print(f"==> [dev] Starting hf-pulse API at http://{addr} (live HTML/CSS/JS reload ON)", flush=True)
    return subprocess.Popen([BIN_PATH], env=env)


def stop_proc(proc):
    if proc is None or proc.poll() is not None:
        return
    proc.terminate()
    try:
        proc.wait(timeout=4)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()


def main():
    proc = None

    def handle_exit(_sig, _frame):
        print("\n==> [dev] Stopping dev server...", flush=True)
        stop_proc(proc)
        sys.exit(0)

    signal.signal(signal.SIGINT, handle_exit)
    signal.signal(signal.SIGTERM, handle_exit)

    if build_api():
        proc = start_api()
    else:
        print("==> [dev] Initial build failed; waiting for .go changes...", flush=True)

    prev = scan_go_mtimes()
    while True:
        time.sleep(POLL_INTERVAL_SEC)
        curr = scan_go_mtimes()
        if curr != prev:
            changed = [p for p, m in curr.items() if prev.get(p) != m]
            removed = [p for p in prev if p not in curr]
            prev = curr
            names = ", ".join(changed[:3] + removed[:3])
            print(f"\n==> [dev] Detected Go change ({names}); rebuilding...", flush=True)
            if build_api():
                stop_proc(proc)
                proc = start_api()
            else:
                print("==> [dev] Build failed; keeping previous server running.", flush=True)


if __name__ == "__main__":
    main()
