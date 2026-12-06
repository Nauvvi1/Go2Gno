#!/usr/bin/env bash
# Run mass fixtures, v0.6 regression matrix and pinned upstream library profiles.
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/v07-$(date -u +%Y%m%dT%H%M%SZ)}"
if [[ -e "$out" ]];then echo 'Choose a new results directory' >&2;exit 1;fi
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go version > "$out/go-version.txt"
bash scripts/qa-v07-mass.sh "$out/mass" || echo 'Mass suite has failures; see reports.' >&2
bash scripts/qa-matrix.sh "$out/matrix" || echo 'Regression matrix has failures; see reports.' >&2
bash scripts/qa-v05.sh "$out/libraries" || echo 'Library QA has failures; see reports.' >&2
printf '\nCombined QA reports: %s\n' "$out"
