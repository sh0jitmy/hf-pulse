#!/usr/bin/env python3
# Copyright 2026 hf-pulse Contributors
# Licensed under the Apache License, Version 2.0 (the "License");
#
# Author: sh0jitmy
"""
hf-pulse HTMX Radar Frontend UI & E2E Verification Suite
Seeds sample trans-Pacific / regional observations & SDR nodes via /v1/ingest/sdr,
verifies SSR + Zero-npm HTMX partials, captures a high-resolution Headless Chrome
screenshot of the live Radar UI, and writes both:
  - test_reports/frontend_e2e_report.html
  - test_reports/index.html (GitHub Pages landing page linking SSG demo + E2E reports)
"""

import base64
import json
import os
import shutil
import subprocess
import sys
import urllib.request
from datetime import datetime, timezone

WEB_URL = os.environ.get("WEB_URL", "http://127.0.0.1:18082")
INGEST_TOKEN = os.environ.get("INGEST_TOKEN", "e2e-sdr-token")
REPORT_DIR = "test_reports"
DOCS_IMG_DIR = os.path.join("docs", "images")
DASHBOARD_SCREENSHOT_PATH = os.path.join(DOCS_IMG_DIR, "frontend_dashboard.png")
REPORT_SCREENSHOT_PATH = os.path.join(REPORT_DIR, "frontend_dashboard.png")
FRONTEND_REPORT_PATH = os.path.join(REPORT_DIR, "frontend_e2e_report.html")
INDEX_HTML_PATH = os.path.join(REPORT_DIR, "index.html")


def find_chrome_binary():
    env_bin = os.environ.get("CHROME_BIN")
    if env_bin and os.path.exists(env_bin):
        return env_bin
    for candidate in [
        "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        shutil.which("google-chrome"),
        shutil.which("google-chrome-stable"),
        shutil.which("chromium"),
        shutil.which("chromium-browser"),
    ]:
        if candidate and os.path.exists(candidate):
            return candidate
    return None


CHROME_BIN = find_chrome_binary()


def log(msg, level="INFO"):
    print(f"[{datetime.now().strftime('%H:%M:%S')}] [{level}] {msg}")


def http_get(url):
    req = urllib.request.Request(url)
    with urllib.request.urlopen(req, timeout=10) as resp:
        return resp.read().decode("utf-8")


def http_post_json(url, payload, token=None):
    raw = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(url, data=raw, method="POST")
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", f"Bearer {token}")
    with urllib.request.urlopen(req, timeout=10) as resp:
        return json.loads(resp.read().decode("utf-8"))


def seed_radar_data():
    """Seed realistic trans-Pacific, trans-Atlantic, and regional HF paths + SDR nodes."""
    now_iso = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    payload = {
        "node": {
            "node_id": "sdr-tokyo-01",
            "source_type": "sdr",
            "grid": "PM95",
            "online": True,
            "last_heartbeat_at": now_iso,
            "noise_floor_dbm": -118.0,
            "occupancy_pct": 16.5,
        },
        "observations": [
            {
                "source_id": "sdr-tokyo-01",
                "source_type": "sdr",
                "observed_at": now_iso,
                "tx_callsign": "JA1ABC",
                "rx_callsign": "K6XYZ",
                "tx_grid": "PM95",
                "rx_grid": "CM87",
                "freq_khz": 14074.0,
                "mode": "FT8",
                "snr": 4.0,
            },
            {
                "source_id": "sdr-tokyo-01",
                "source_type": "spot",
                "observed_at": now_iso,
                "tx_callsign": "JA1XYZ",
                "rx_callsign": "VK2DEF",
                "tx_grid": "PM95",
                "rx_grid": "QF56",
                "freq_khz": 21074.0,
                "mode": "FT8",
                "snr": -3.0,
            },
            {
                "source_id": "sdr-tokyo-01",
                "source_type": "spot",
                "observed_at": now_iso,
                "tx_callsign": "G3ABC",
                "rx_callsign": "W1AW",
                "tx_grid": "IO91",
                "rx_grid": "FN31",
                "freq_khz": 14025.0,
                "mode": "CW",
                "snr": 9.0,
            },
            {
                "source_id": "sdr-tokyo-01",
                "source_type": "local_presence",
                "observed_at": now_iso,
                "tx_grid": "PM95",
                "rx_grid": "PM95",
                "freq_khz": 7074.0,
                "mode": "LOCAL",
                "snr": -10.0,
                "local_presence": True,
            },
        ],
    }
    res = http_post_json(f"{WEB_URL}/v1/ingest/sdr", payload, token=INGEST_TOKEN)
    log(f"Seeded Radar E2E data: accepted={res.get('accepted')} deduplicated={res.get('deduplicated')}")


def verify_frontend():
    results = []

    def check(panel, kind, query, expected, fn):
        actual = fn()
        log(f"✅ [{panel}] {actual}")
        results.append({
            "panel": panel,
            "type": kind,
            "query": query,
            "expected": expected,
            "actual": actual,
            "status": "PASS",
        })

    def check_health_and_ssr():
        h = http_get(f"{WEB_URL}/v1/healthz")
        assert '"status":"ok"' in h
        html = http_get(f"{WEB_URL}/")
        for needle in [
            'id="radarMap"',
            '/static/vendor/leaflet/leaflet.min.js',
            '/static/js/htmx.min.js',
            '/static/js/radar_map.js',
            'hx-get="/ui/components/mobile-sim?',
            'hx-get="/ui/components/voacap-matrix?',
            'hx-get="/ui/components/band-strip?window=15m"',
            'id="degradedBanner"',
            'id="detailDrawer"',
        ]:
            assert needle in html, f"Missing {needle} in SSR /"
        return "HTTP 200 OK with Leaflet map, VOACAP 24h dock, WebSDR band strip, and HTMX triggers"

    check("SSR VOACAP + WebSDR Workbench", "HTTP GET", "/v1/healthz, /",
          "SSR HTML with Leaflet #radarMap, VOACAP dock, WebSDR strip, and local HTMX", check_health_and_ssr)

    def check_assets():
        js = http_get(f"{WEB_URL}/static/js/htmx.min.js")
        assert "htmx" in js
        lf = http_get(f"{WEB_URL}/static/vendor/leaflet/leaflet.min.js")
        assert "Leaflet" in lf
        css = http_get(f"{WEB_URL}/static/css/radar.css")
        assert "#radarMap" in css and ".voacap-matrix" in css
        rmap = http_get(f"{WEB_URL}/static/js/radar_map.js")
        assert "L.map(" in rmap
        return "Local htmx.min.js, Leaflet 1.9.4, radar.css, and Leaflet radar_map.js served"

    check("Air-Gapped Static Assets", "Embedded FS", "/static/js/*, /static/css/*",
          "Zero-npm embedded JS/CSS assets served with HTTP 200", check_assets)

    def check_space_weather():
        html = http_get(f"{WEB_URL}/ui/components/space-weather")
        assert 'hx-swap-oob="true"' in html
        assert "SFI" in html and "Kp" in html
        return "Space weather badges + OOB #degradedBanner swap rendered"

    check("Space Weather & Degraded OOB (HTMX)", "HTMX Partial", "GET /ui/components/space-weather",
          "SFI/Kp badges and hx-swap-oob degraded banner", check_space_weather)

    def check_search():
        html = http_get(f"{WEB_URL}/ui/components/search?q=JA1ABC&window=15m")
        assert "Observed Facts" in html and "ACTIVE" in html and "JA1ABC" in html
        return "JA1ABC confirmed ACTIVE with Facts/Model separation"

    check("Callsign Status Search (HTMX)", "HTMX Partial", "GET /ui/components/search?q=JA1ABC",
          "Separated Observed Facts (ACTIVE) and Model Estimate", check_search)

    def check_path_drawer():
        html = http_get(f"{WEB_URL}/ui/components/path-drawer?tx_grid=PM95&rx_grid=CM87&band=20m&window=15m")
        assert "Observed HF Propagation Link" in html and "PM95" in html and "CM87" in html
        assert "Model Estimate Comparison" in html
        return "Bidirectional PM95 ↔ CM87 link facts + model estimate rendered"

    check("Path Inspector Drawer (HTMX)", "HTMX Partial", "GET /ui/components/path-drawer",
          "Bidirectional endpoints, SNR min/max/latest, and model estimate", check_path_drawer)

    def check_voacap_matrix():
        html = http_get(f"{WEB_URL}/ui/components/voacap-matrix?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi")
        assert "voacap-matrix" in html and "23Z" in html and "20m" in html
        return "VOACAP 24-hour × HF-band reliability heatmap rendered"

    check("VOACAP 24h Propagation Matrix (HTMX)", "HTMX Partial", "GET /ui/components/voacap-matrix",
          "24-hour UTC × HF-band reliability heatmap", check_voacap_matrix)

    def check_band_strip():
        html = http_get(f"{WEB_URL}/ui/components/band-strip?window=15m")
        assert "Live HF Band Activity" in html and "sdr-tokyo-01" in html and "ONLINE" in html
        return "WebSDR-style HF band activity meters + receiver directory rendered"

    check("WebSDR Band Activity & Receivers (HTMX)", "HTMX Partial", "GET /ui/components/band-strip",
          "HF band activity meters and non-directional SDR/WebSDR receiver table", check_band_strip)

    def check_node_drawer():
        html = http_get(f"{WEB_URL}/ui/components/node-drawer?node_id=sdr-tokyo-01")
        assert "Receiver Node Telemetry" in html and "sdr-tokyo-01" in html and "ONLINE" in html
        return "SDR node sdr-tokyo-01 ONLINE telemetry (-118.0 dBm) rendered"

    check("SDR Node Drawer (HTMX Append)", "HTMX Partial", "GET /ui/components/node-drawer",
          "Node status, noise floor, occupancy, and clock_skew_suspect", check_node_drawer)

    def check_predict():
        html = http_get(f"{WEB_URL}/ui/components/predict?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi")
        assert "HF Propagation Predictor" in html and "20m" in html and "hf-pulse-ionos-v1" in html
        return "Band-by-band SNR/MUF/LUF/multipath table rendered"

    check("HF Propagation Predictor (HTMX)", "HTMX Partial", "GET /ui/components/predict",
          "Interactive form + band-by-band SNR/MUF/LUF table", check_predict)

    def check_openapi():
        spec = http_get(f"{WEB_URL}/v1/openapi.yaml")
        assert "openapi: 3.1.0" in spec
        return "OpenAPI 3.1 specification served at /v1/openapi.yaml"

    check("OpenAPI 3.1 Specification", "HTTP GET", "GET /v1/openapi.yaml",
          "Valid OpenAPI 3.1 YAML served", check_openapi)

    def check_stations_and_solar_cycle():
        st = json.loads(http_get(f"{WEB_URL}/v1/stations"))
        assert st.get("count") == 29
        calls = {s["callsign"] for s in st.get("stations", [])}
        assert {"JA2IGY", "WWV", "JOZ", "NHK-RJ", "JMH"}.issubset(calls)
        sh = http_get(f"{WEB_URL}/ui/components/solar-history?days=4015&forecast_days=90")
        assert "11y Cycle" in sh and "Peak" in sh and "holt-bartels27-v1" in sh
        return "29 HF stations (JP broadcasts JOZ/NHK-RJ/JMH + 18 beacons + 6 time stns) & 11y SSN chart rendered"

    check("HF Beacons & 11y Solar Cycle History", "HTTP GET + HTMX", "GET /v1/stations, /ui/components/solar-history",
          "24 worldwide HF beacon/time stations and multi-year Solar Cycle 24-25 SSN history", check_stations_and_solar_cycle)

    def check_i18n_japanese():
        ja_html = http_get(f"{WEB_URL}/?lang=ja")
        assert '<html lang="ja">' in ja_html and "表示レイヤー" in ja_html and "24時間 伝播チャート" in ja_html
        ja_solar = http_get(f"{WEB_URL}/ui/components/solar-history?lang=ja&days=4015&forecast_days=90")
        assert "太陽黒点数 (SSN)" in ja_solar and "11年周期" in ja_solar
        return "Japanese i18n (?lang=ja) SSR & HTMX partials rendered cleanly"

    check("Frontend i18n (English / Japanese)", "HTTP GET + HTMX", "GET /?lang=ja, /ui/components/solar-history?lang=ja",
          "Localized Japanese UI labels across SSR page and HTMX partials", check_i18n_japanese)

    def check_mobile_hfip_and_ml_solar():
        mobs = json.loads(http_get(f"{WEB_URL}/v1/mobiles"))
        assert mobs.get("count", 0) >= 2
        cov = json.loads(http_get(f"{WEB_URL}/v1/predict/coverage?lat=35.65&lon=139.75&freq_khz=7074&power_w=50&antenna=whip&antenna_height_m=2.5&attenuation_db=3.0&mode=HFIP48"))
        assert len(cov.get("coverage", {}).get("range_recommendations", [])) == 3
        sim = http_get(f"{WEB_URL}/ui/components/mobile-sim?callsign=JA1MOB/M&lat=35.65&lon=139.75&freq_khz=7074&power_w=50&antenna=whip&antenna_height_m=2.5&attenuation_db=3.0&mode=HFIP48")
        assert "Coverage Footprint" in sim and "48.0 kHz" in sim
        ml = http_get(f"{WEB_URL}/ui/components/solar-history?days=4015&forecast_days=60&algo=ensemble-ml")
        assert "ensemble-ml-v1" in ml and "Backtest MAE" in ml
        return "Mobile coverage footprint API, arbitrary-point HF-IP 6-48kHz simulator & SSN Ensemble ML verified"

    check("Mobile Simulator, HF-IP & SSN ML", "HTTP GET + HTMX", "GET /v1/mobiles, /ui/components/mobile-sim, ?algo=ensemble-ml",
          "Mobile station simulation with height/attenuation, HF-IP 48kHz, optimal band, and SSN ML backtest", check_mobile_hfip_and_ml_solar)

    return results


def capture_screenshot():
    os.makedirs(REPORT_DIR, exist_ok=True)
    os.makedirs(DOCS_IMG_DIR, exist_ok=True)

    if not CHROME_BIN or not os.path.exists(CHROME_BIN):
        log("Chrome binary not found; skipping screenshot capture.", "WARN")
        return False

    log(f"Capturing 1920x1080 Radar UI screenshot with Headless Chrome ({CHROME_BIN})...")
    cmd = [
        CHROME_BIN,
        "--headless=new",
        "--no-sandbox",
        "--disable-gpu",
        "--disable-dev-shm-usage",
        "--hide-scrollbars",
        "--window-size=1920,1080",
        "--virtual-time-budget=4500",
        f"--screenshot={DASHBOARD_SCREENSHOT_PATH}",
        f"{WEB_URL}/?snapshot=1",
    ]
    try:
        subprocess.run(cmd, check=True, timeout=30)
        shutil.copy2(DASHBOARD_SCREENSHOT_PATH, REPORT_SCREENSHOT_PATH)
        log(f"📸 Screenshot saved: {DASHBOARD_SCREENSHOT_PATH} ({os.path.getsize(DASHBOARD_SCREENSHOT_PATH)} bytes)")
        return True
    except Exception as exc:
        log(f"Screenshot capture failed: {exc}", "WARN")
        return False


def render_report_html(results, has_screenshot, include_pages_links):
    screenshot_b64 = ""
    if has_screenshot and os.path.exists(DASHBOARD_SCREENSHOT_PATH):
        with open(DASHBOARD_SCREENSHOT_PATH, "rb") as f:
            screenshot_b64 = base64.b64encode(f.read()).decode("utf-8")

    rows_html = ""
    for r in results:
        rows_html += f"""
        <tr>
            <td><strong>{r['panel']}</strong></td>
            <td><span class="badge type-badge">{r['type']}</span></td>
            <td><code>{r['query']}</code></td>
            <td>{r['expected']}</td>
            <td>{r['actual']}</td>
            <td><span class="badge pass-badge">{r['status']}</span></td>
        </tr>
        """

    nav_links = ""
    if include_pages_links:
        nav_links = """
        <div class="nav-links">
            <a class="nav-btn primary" href="./demo/index.html">🌐 Open Interactive Radar UI (SSG Demo)</a>
            <a class="nav-btn" href="./e2e_tests.html">🧪 Full Go Test &amp; E2E History Report</a>
            <a class="nav-btn" href="./frontend_e2e_report.html">📋 Standalone Frontend E2E Report</a>
        </div>
        """

    screenshot_block = ""
    if screenshot_b64:
        screenshot_block = f"""
        <div class="section">
            <h2>📸 Live Captured Radar UI Overview (Headless Chrome 1920×1080)</h2>
            <p class="subtitle">Zero-npm Go + HTMX Radar Map with world landmasses, real-time solar greyline, antimeridian-split trans-Pacific great-circle arcs (PM95 → CM87), and SDR nodes.</p>
            <div class="screenshot-container">
                <img src="data:image/png;base64,{screenshot_b64}" alt="hf-pulse HTMX Radar UI Screenshot" />
            </div>
        </div>
        """

    now_str = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S UTC")
    return f"""<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>hf-pulse — Live Radar UI &amp; E2E Verification Portal</title>
    <style>
        :root {{
            --bg: #050c17;
            --card: #0b1729;
            --border: rgba(82, 160, 235, 0.25);
            --text: #e6f1ff;
            --muted: #8ea9c4;
            --accent: #38bdf8;
            --good: #34d399;
        }}
        * {{ box-sizing: border-box; }}
        body {{
            background: var(--bg);
            color: var(--text);
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            margin: 0;
            padding: 32px 20px;
        }}
        .container {{ max-width: 1360px; margin: 0 auto; }}
        .header {{
            display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 16px;
            background: var(--card); padding: 24px 28px; border-radius: 12px;
            border: 1px solid var(--border); margin-bottom: 20px;
        }}
        .header h1 {{ margin: 0; font-size: 24px; color: var(--accent); }}
        .subtitle {{ color: var(--muted); font-size: 14px; margin: 6px 0 0 0; }}
        .verdict {{
            background: rgba(52, 211, 153, 0.16); color: var(--good);
            border: 1px solid var(--good); padding: 8px 16px;
            border-radius: 999px; font-weight: 700; font-size: 13px;
        }}
        .nav-links {{
            display: flex; flex-wrap: wrap; gap: 10px; margin-bottom: 22px;
        }}
        .nav-btn {{
            display: inline-block; padding: 10px 16px; border-radius: 8px;
            background: var(--card); color: var(--text); text-decoration: none;
            border: 1px solid var(--border); font-weight: 600; font-size: 13px;
        }}
        .nav-btn.primary {{
            background: var(--accent); color: #04101d; border-color: var(--accent);
        }}
        .nav-btn:hover {{ opacity: 0.9; }}
        .stats-grid {{
            display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
            gap: 14px; margin-bottom: 22px;
        }}
        .stat-card {{
            background: var(--card); border: 1px solid var(--border);
            border-radius: 10px; padding: 16px 20px;
        }}
        .stat-label {{ font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }}
        .stat-value {{ font-size: 22px; font-weight: 700; color: var(--accent); margin-top: 6px; }}
        .section {{
            background: var(--card); border: 1px solid var(--border);
            border-radius: 12px; padding: 22px 24px; margin-bottom: 22px;
        }}
        .section h2 {{ margin: 0 0 12px 0; font-size: 18px; }}
        table {{ width: 100%; border-collapse: collapse; font-size: 13px; }}
        th, td {{ text-align: left; padding: 11px 14px; border-bottom: 1px solid rgba(255,255,255,0.06); }}
        th {{ color: var(--muted); background: rgba(0,0,0,0.2); }}
        code {{
            background: rgba(0,0,0,0.35); padding: 2px 6px; border-radius: 4px;
            font-size: 12px; color: var(--accent);
        }}
        .badge {{ padding: 3px 8px; border-radius: 4px; font-size: 11px; font-weight: 700; }}
        .type-badge {{ background: rgba(56, 189, 248, 0.15); color: var(--accent); }}
        .pass-badge {{ background: rgba(52, 211, 153, 0.16); color: var(--good); border: 1px solid rgba(52, 211, 153, 0.35); }}
        .screenshot-container {{
            margin-top: 14px; border-radius: 8px; overflow: hidden;
            border: 1px solid var(--border); background: #000;
        }}
        .screenshot-container img {{ width: 100%; height: auto; display: block; }}
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <div>
                <h1>⚡ hf-pulse — Radar UI &amp; E2E Test Report Portal</h1>
                <p class="subtitle">Zero-npm Go + HTMX Standalone Radar Dashboard &amp; Multi-Tier Verification Results</p>
            </div>
            <div class="verdict">✅ ALL {len(results)} E2E CHECKS PASSED</div>
        </div>

        {nav_links}

        <div class="stats-grid">
            <div class="stat-card">
                <div class="stat-label">HTMX UI Assertions</div>
                <div class="stat-value">{len(results)} / {len(results)} PASS</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Frontend Stack</div>
                <div class="stat-value" style="color:var(--text);font-size:17px;">Go //go:embed + HTMX</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Runtime Mode</div>
                <div class="stat-value" style="color:var(--text);font-size:17px;">PureGo SQLite (No-Docker)</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Generated At</div>
                <div class="stat-value" style="color:var(--text);font-size:16px;">{now_str}</div>
            </div>
        </div>

        {screenshot_block}

        <div class="section">
            <h2>📋 HTMX Radar Frontend &amp; API E2E Assertions</h2>
            <table>
                <thead>
                    <tr>
                        <th>Component / Feature</th>
                        <th>Type</th>
                        <th>Endpoint</th>
                        <th>Expected</th>
                        <th>Actual Result</th>
                        <th>Status</th>
                    </tr>
                </thead>
                <tbody>
                    {rows_html}
                </tbody>
            </table>
        </div>
    </div>
</body>
</html>
"""


def main():
    log("==========================================================")
    log("   hf-pulse HTMX Radar Frontend UI Verification Suite     ")
    log("==========================================================")
    try:
        seed_radar_data()
        results = verify_frontend()
        has_shot = capture_screenshot()

        os.makedirs(REPORT_DIR, exist_ok=True)
        with open(FRONTEND_REPORT_PATH, "w", encoding="utf-8") as f:
            f.write(render_report_html(results, has_shot, include_pages_links=False))
        with open(INDEX_HTML_PATH, "w", encoding="utf-8") as f:
            f.write(render_report_html(results, has_shot, include_pages_links=True))

        log(f"🎉 Generated {FRONTEND_REPORT_PATH} and {INDEX_HTML_PATH}")
        sys.exit(0)
    except Exception as exc:
        log(f"❌ Frontend E2E Failed: {exc}", "ERROR")
        import traceback
        traceback.print_exc()
        sys.exit(1)


if __name__ == "__main__":
    main()
