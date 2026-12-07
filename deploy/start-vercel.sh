#!/bin/sh
set -eu
port=${PORT:-8080}
workers=${GO2GNO_WORKERS:-1}
case "$port" in ''|*[!0-9]*) echo 'Invalid PORT' >&2; exit 1;; esac
# Always use sandbox mode on Vercel. If not configured, conversion still works
# and validation reports unavailable. Never run untrusted Gno on the web host.
exec /usr/local/bin/go2gno serve -addr "0.0.0.0:$port" -validator sandbox -workers "$workers"
