#!/usr/bin/env bash
# Trusted, bundled fixtures only. GO2GNO_QA_OFFLINE=1 skips GnoVM, not Go checks.
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/mass-v07-$(date -u +%Y%m%dT%H%M%SZ)}"
if [[ -e "$out" ]];then echo 'Choose a new results directory' >&2;exit 1;fi
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go version > "$out/go-version.txt"
go build -o "$out/go2gno" ./cmd/go2gno || exit 1
go test -count=1 -json ./examples/mass_v07/... > "$out/original-go.jsonl" 2>&1 || { echo 'Original fixture tests failed';exit 1; }
for fixture in examples/mass_v07/*; do
  [[ -d "$fixture" ]] || continue
  name="${fixture##*/}"
  flags=()
  if [[ "${GO2GNO_QA_OFFLINE:-0}" != 1 ]];then flags=(-validate -validator docker);fi
  if "$out/go2gno" convert -closed-world "${flags[@]}" -out "$out/$name" "$fixture" > "$out/$name.log" 2>&1;then
    echo "$name: command passed (inspect test counts)"
  else
    echo "$name: failed, blocked or unavailable"
  fi
done
python3 scripts/qa-v07-mass-report.py "$out"
