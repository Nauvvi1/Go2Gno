#!/usr/bin/env python3
"""Set the public HTTPS backend origin in the root Vercel configuration."""
import argparse
import ipaddress
import json
from pathlib import Path
from urllib.parse import urlsplit

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("origin", help="HTTPS origin of the VPS backend, without /api")
args = parser.parse_args()
origin = args.origin.strip().rstrip("/")
try:
    url = urlsplit(origin)
    port = url.port
except ValueError as exc:
    parser.error(str(exc))
host = url.hostname or ""
if (url.scheme != "https" or not host or url.username or url.password or
        url.path or url.query or url.fragment or any(c.isspace() for c in origin) or
        host.endswith((".invalid", ".localhost", ".local")) or
        host in {"localhost", "example.com", "example.org", "example.net"} or
        host.endswith((".example.com", ".example.org", ".example.net"))):
    parser.error("Enter a real public HTTPS origin, for example https://api.your-domain.tld (without /api).")
try:
    ip = ipaddress.ip_address(host)
except ValueError:
    if "." not in host:
        parser.error("Use a public DNS name with a valid TLS certificate.")
else:
    if not ip.is_global:
        parser.error("Private and loopback IP addresses cannot be reached by Vercel.")
config = Path(__file__).resolve().parents[1] / "vercel.json"
data = json.loads(config.read_text(encoding="utf-8"))
matches = [route for route in data.get("rewrites", []) if route.get("source") == "/api/:path*"]
if len(matches) != 1:
    parser.error("Expected exactly one /api/:path* rewrite in vercel.json.")
matches[0]["destination"] = origin + "/api/:path*"
config.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
print("Configured:", matches[0]["destination"])
print("Before deployment, verify:", origin + "/api/health")
