#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
for file in index.html app.js style.css mark.svg; do
  if [[ ! -s "internal/webapp/static/$file" ]]; then
    echo "Missing frontend file: internal/webapp/static/$file" >&2
    exit 1
  fi
done
if grep -q 'api.example.invalid' vercel.json; then
  echo 'WARNING: API backend has not been configured. The frontend will deploy, but conversion and validation will not work.' >&2
  echo 'Run: python3 deploy/configure-vercel.py https://YOUR_REAL_BACKEND_HOST' >&2
fi
printf '%s\n' 'Go2Gno static frontend ready.'
