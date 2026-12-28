#!/usr/bin/env python3
# Copyright 2026 hf-pulse Contributors
# Licensed under the Apache License, Version 2.0 (the "License");
#
# Author: sh0jitmy
"""
GitHub Pages Artifact Verification Gate (PR-time CI guard).

Validates that the generated Pages bundle directory (default: test_reports/)
contains a valid index.html, UI screenshot, SSG demo, E2E test report, valid
history.json, readable permissions, and zero broken relative href/src links.
Exits non-zero on any violation so broken Pages deployments are blocked in PR CI.
"""

import json
import os
import re
import stat
import sys
import urllib.parse

MIN_SCREENSHOT_BYTES = 10_000
LINK_RE = re.compile(r'(?:href|src)=["\']([^"\']+)["\']', re.IGNORECASE)


def fail(errors, msg):
    print(f"❌ {msg}")
    errors.append(msg)


def check_file_nonempty(root, rel, errors, min_bytes=1):
    path = os.path.join(root, rel)
    if not os.path.isfile(path):
        fail(errors, f"Missing required file: {path}")
        return None
    size = os.path.getsize(path)
    if size < min_bytes:
        fail(errors, f"File too small ({size} < {min_bytes} bytes): {path}")
        return None
    print(f"✅ Found {rel} ({size} bytes)")
    return path


def check_relative_links(root, html_rel, errors):
    html_path = os.path.join(root, html_rel)
    if not os.path.isfile(html_path):
        return
    base_dir = os.path.dirname(html_path)
    with open(html_path, "r", encoding="utf-8") as f:
        content = f.read()

    for raw in LINK_RE.findall(content):
        if raw.startswith(("http://", "https://", "data:", "mailto:", "#", "//")):
            continue
        parsed = urllib.parse.urlparse(raw)
        target_rel = parsed.path
        if not target_rel or target_rel.startswith("/"):
            continue
        target_path = os.path.normpath(os.path.join(base_dir, target_rel))
        if not os.path.isfile(target_path) or os.path.getsize(target_path) == 0:
            fail(errors, f"Broken relative link in {html_rel}: {raw} -> {target_path}")


def check_permissions(root, errors):
    for dirpath, _, filenames in os.walk(root):
        for name in filenames:
            full = os.path.join(dirpath, name)
            mode = os.stat(full).st_mode
            if not (mode & stat.S_IROTH):
                fail(errors, f"File is not world-readable (mode {oct(mode & 0o777)}): {full}")


def verify(root):
    errors = []
    print(f"==> Verifying GitHub Pages artifact directory: {root}")

    if not os.path.isdir(root):
        fail(errors, f"Pages artifact directory does not exist: {root}")
        return errors

    # 1. Required core files
    index_path = check_file_nonempty(root, "index.html", errors, min_bytes=500)
    check_file_nonempty(root, "frontend_e2e_report.html", errors, min_bytes=500)
    check_file_nonempty(root, "e2e_tests.html", errors, min_bytes=500)
    check_file_nonempty(root, "frontend_dashboard.png", errors, min_bytes=MIN_SCREENSHOT_BYTES)
    check_file_nonempty(root, os.path.join("demo", "index.html"), errors, min_bytes=200)
    check_file_nonempty(root, os.path.join("demo", "static", "js", "htmx.min.js"), errors, min_bytes=1000)
    check_file_nonempty(root, os.path.join("demo", "static", "js", "radar_map.js"), errors, min_bytes=500)
    check_file_nonempty(root, os.path.join("demo", "static", "css", "radar.css"), errors, min_bytes=500)
    check_file_nonempty(root, os.path.join("demo", "static", "vendor", "leaflet", "leaflet.min.js"), errors, min_bytes=50000)
    check_file_nonempty(root, os.path.join("demo", "static", "vendor", "leaflet", "leaflet.min.css"), errors, min_bytes=5000)
    check_file_nonempty(root, os.path.join("demo", "static", "data", "world_110m.geojson"), errors, min_bytes=50000)

    # 2. Validate embedded screenshot in index.html (catches Headless Chrome silent timeout)
    if index_path:
        with open(index_path, "r", encoding="utf-8") as f:
            idx_html = f.read()
        if "data:image/png;base64," not in idx_html:
            fail(errors, "index.html does not contain an embedded base64 UI screenshot")
        else:
            print("✅ Verified embedded UI screenshot in index.html")

    # 3. Validate history.json syntax & content
    hist_path = check_file_nonempty(root, "history.json", errors, min_bytes=2)
    if hist_path:
        try:
            with open(hist_path, "r", encoding="utf-8") as f:
                hist = json.load(f)
            if not isinstance(hist, list) or len(hist) == 0:
                fail(errors, "history.json must be a non-empty JSON array")
            else:
                print(f"✅ Validated history.json ({len(hist)} run(s))")
        except Exception as exc:
            fail(errors, f"Invalid JSON in history.json: {exc}")

    # 4. Validate all local relative href/src links in HTML pages
    check_relative_links(root, "index.html", errors)
    check_relative_links(root, os.path.join("demo", "index.html"), errors)

    # 5. Validate readable file permissions for static hosting
    check_permissions(root, errors)

    return errors


def main():
    root = sys.argv[1] if len(sys.argv) > 1 else "test_reports"
    errors = verify(root)
    if errors:
        print(f"\n❌ GitHub Pages artifact verification FAILED with {len(errors)} error(s).")
        sys.exit(1)
    print("\n✅ GitHub Pages artifact verification PASSED (ready to publish)!")
    sys.exit(0)


if __name__ == "__main__":
    main()
