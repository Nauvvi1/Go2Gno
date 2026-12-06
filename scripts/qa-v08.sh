#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/v08-$(date -u +%Y%m%dT%H%M%SZ)}"
[[ ! -e "$out" ]] || { echo 'Choose a new results directory' >&2;exit 1; }
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go version > "$out/go-version.txt"
status=0
for fixture in examples/mass_v08 examples/mass_v07 examples/matrix;do
  name="${fixture##*/}"
  if bash scripts/qa-v08-suite.sh "$fixture" "$out/$name";then printf '%s\tPASS\n' "$name" >> "$out/suites.tsv";else printf '%s\tFAILED_OR_INCOMPLETE\n' "$name" >> "$out/suites.tsv";status=1;fi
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
