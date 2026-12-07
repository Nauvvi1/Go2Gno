#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
fixture="${1:?fixture directory required}"
out="${2:?results path required}"
[[ -f "$fixture/manifest.tsv" ]] || { echo "Missing fixture manifest: $fixture" >&2; exit 1; }
[[ ! -e "$out" ]] || { echo "Choose a fresh output directory" >&2; exit 1; }
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go version > "$out/go-version.txt"
go build -o "$out/go2gno" ./cmd/go2gno || exit 1
go test -count=1 -json "./$fixture/..." > "$out/original-go.jsonl" 2>&1 || { echo "Original fixture tests failed" >&2; exit 1; }
flags=()
mode=(-closed-world)
if [[ "${GO2GNO_QA_DEFAULT:-0}" == 1 ]]; then mode=();fi
if [[ "${GO2GNO_QA_OFFLINE:-0}" != 1 ]];then flags=(-validate -validator docker);fi
while IFS=$'\t' read -r name expected; do
  name="${name%$'\r'}"; expected="${expected%$'\r'}"
  [[ "$name" != fixture && -n "$name" ]] || continue
  if [[ ! -d "$fixture/$name" ]]; then echo "Missing fixture: $name" >&2; continue; fi
  "$out/go2gno" convert ${mode[@]+"${mode[@]}"} ${flags[@]+"${flags[@]}"} -out "$out/$name" "$fixture/$name" > "$out/$name.log" 2>&1 || echo "$name: blocked or failed" >&2
done < "$fixture/manifest.tsv"
python3 scripts/qa-v08-mass-report.py "$out" "$fixture"
