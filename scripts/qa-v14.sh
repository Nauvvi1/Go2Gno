#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/v14-$(date -u +%Y%m%dT%H%M%SZ)}"
[[ ! -e "$out" ]] || { echo 'Choose a new results directory' >&2;exit 1; }
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go version > "$out/go-version.txt"
status=0
# Fail early if any fixture is missing instead of producing misleading partial results.
for fixture in examples/mass_v12 examples/mass_v11 examples/mass_v10 examples/mass_v09 examples/mass_v08 examples/mass_v07 examples/matrix; do
  [[ -f "$fixture/manifest.tsv" ]] || { echo "Missing fixture manifest: $fixture" >&2; exit 1; }
  while IFS=$'\t' read -r name expected; do
    [[ "$name" != fixture && -n "$name" ]] || continue
    [[ -d "$fixture/$name" ]] || { echo "Missing fixture: $fixture/$name" >&2; exit 1; }
  done < "$fixture/manifest.tsv"
done
for fixture in examples/mass_v12 examples/mass_v11 examples/mass_v10 examples/mass_v09 examples/mass_v08 examples/mass_v07 examples/matrix;do
  name="${fixture##*/}"
  default_mode=0; [[ "$name" != mass_v12 ]] || default_mode=1
  if GO2GNO_QA_DEFAULT="$default_mode" bash scripts/qa-v08-suite.sh "$fixture" "$out/$name" 2>&1 | tee "$out/$name.log";then printf '%s\tPASS\n' "$name" >> "$out/suites.tsv";else printf '%s\tFAILED_OR_INCOMPLETE\n' "$name" >> "$out/suites.tsv";status=1;fi
done
if [[ "${GO2GNO_QA_OFFLINE:-0}" != 1 ]];then
  if [[ ! -f examples/advanced/advanced.go || ! -f examples/v05/main.go ]];then echo 'Missing earlier fixtures; restore the entire release' >&2;status=1;fi
  bash scripts/qa-v05.sh "$out/libraries" || status=1
  python3 - "$out/libraries/summary.csv" <<'PY' || status=1
import csv,sys,pathlib
p=pathlib.Path(sys.argv[1]);rows=list(csv.DictReader(p.open())) if p.is_file() else []
expected={'advanced_fixture','v05_fixture','iancoleman_strcase','cespare_xxhash','tidwall_pretty','tidwall_pretty_original_subset','gosimple_slug','dustin_go-humanize','shopspring_decimal','deckarep_golang-set','tidwall_btree','samber_lo','samber_lo_offline'}
actual={r['project'] for r in rows if r['profile']=='targeted' and r['validation']!='no_report'}
full_expected={'iancoleman_strcase','cespare_xxhash','tidwall_pretty','gosimple_slug','dustin_go-humanize','shopspring_decimal','deckarep_golang-set','tidwall_btree','samber_lo'}
full_actual={r['project'] for r in rows if r['profile']=='full' and r['validation']!='no_report'}
missing=(expected-actual)|{'full/'+name for name in full_expected-full_actual}
if missing:print('Missing library reports:',sorted(missing));sys.exit(1)
print('Library reports complete; individual blockers remain visible.')
PY
fi
printf '\nCombined QA reports: %s\n' "$out"
exit "$status"
