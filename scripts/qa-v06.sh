#!/usr/bin/env bash
# Run all pinned upstream profiles and the independent feature matrix.
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/v06-$(date -u +%Y%m%dT%H%M%SZ)}"
if [[ -e "$out" ]];then echo 'Choose a new results directory' >&2;exit 1;fi
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
bash scripts/qa-matrix.sh "$out/matrix" || exit 1
bash scripts/qa-v05.sh "$out/libraries" || exit 1
printf '\nCombined QA reports: %s\n' "$out"
