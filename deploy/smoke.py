#!/usr/bin/env python3
"""Test a deployed Go2Gno frontend/API using a trusted minimal Go program."""
import argparse
import json
import urllib.error
import urllib.request

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("url", help="Public Vercel URL or backend HTTPS origin")
p.add_argument("--validate", action="store_true", help="Request Docker GnoVM validation")
p.add_argument("--api-only", action="store_true", help="Skip the static frontend check")
a = p.parse_args()
base = a.url.rstrip("/")
def request(path, data=None):
    headers = {"Accept": "application/json"} if path.startswith("/api/") else {}
    if data is not None:
        headers["Content-Type"] = "application/json"
        data = json.dumps(data).encode()
    req = urllib.request.Request(base + path, data=data, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=115) as r:
            return r.read(), r.headers
    except urllib.error.HTTPError as e:
        raise SystemExit(f"FAIL {path}: HTTP {e.code}: {e.read(500).decode(errors='replace')}") from e
    except (OSError, urllib.error.URLError) as e:
        raise SystemExit(f"FAIL {path}: {e}") from e
if not a.api_only:
    raw, h = request("/")
    if "Go2Gno" not in raw.decode(errors="replace"):
        raise SystemExit("FAIL: root does not look like the Go2Gno frontend")
    for path in ("/app.js", "/style.css", "/mark.svg"):
        body, h = request(path)
        if not body or "text/html" in h.get("Content-Type", ""):
            raise SystemExit("FAIL: missing asset " + path)
    print("PASS frontend and assets")
raw, _ = request("/api/health")
health = json.loads(raw)
print("PASS API health:", json.dumps(health, ensure_ascii=False))
files = [{"name": "main.go", "content": 'package main\nimport "fmt"\nfunc main(){fmt.Println(42)}\n'}]
if a.validate:
    files.append({"name": "main_test.go", "content": 'package main\nimport "testing"\nfunc TestMainExample(t *testing.T){main()}\n'})
raw, _ = request("/api/convert", {"files": files, "architecture": "auto", "validate": a.validate})
r = json.loads(raw)
if r.get("errors") != 0 or not any(f.get("name", "").endswith(".gno") for f in r.get("files", [])):
    raise SystemExit("FAIL conversion: " + json.dumps(r.get("diagnostics", r), ensure_ascii=False)[:2000])
print("PASS conversion")
if a.validate:
    v = r.get("validation") or {}
    if v.get("status") != "passed" or not v.get("testsPassed", 0):
        raise SystemExit("FAIL GnoVM: " + json.dumps(v, ensure_ascii=False)[:2000])
    print("PASS GnoVM validation:", v.get("testsPassed"), "test events")
