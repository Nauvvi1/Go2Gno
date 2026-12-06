#!/usr/bin/env bash
# Run independent trusted fixtures through Go and then official GnoVM.
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/matrix-v06-$(date -u +%Y%m%dT%H%M%SZ)}"
if [[ -e "$out" ]];then echo "Choose a fresh output directory" >&2;exit 1;fi
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go build -o "$out/go2gno" ./cmd/go2gno || exit 1
go test -count=1 -json ./examples/matrix/... > "$out/original-go.jsonl" 2>&1 || { echo 'Original fixture tests failed';exit 1; }
for fixture in examples/matrix/*; do
  [[ -d "$fixture" ]] || continue
  name="${fixture##*/}"
  if "$out/go2gno" convert -closed-world -validate -validator docker -out "$out/$name" "$fixture" > "$out/$name.log" 2>&1;then
    echo "$name: command passed (inspect test counts)"
  else
    echo "$name: failed, blocked or unavailable"
  fi
done
python3 - "$out" <<'PY'
import csv,json,pathlib,sys
p=pathlib.Path(sys.argv[1]);rows=[]
for log in sorted(p.glob('*.log')):
    report=log.with_suffix('')/'go2gno-report.json'
    d=json.loads(report.read_text()) if report.exists() else {}
    v=d.get('validation',{})
    rows.append({'fixture':log.stem,'errors':d.get('errors',''),'warnings':d.get('warnings',''),'changes':d.get('changes',''),'status':v.get('status','no_report'),'passed':v.get('testsPassed',''),'failed':v.get('testsFailed',''),'skipped':v.get('testsSkipped',''),'gas_samples':len(v.get('gasSamples',[]))})
if rows:
    with (p/'summary.csv').open('w',newline='') as f:
        w=csv.DictWriter(f,fieldnames=rows[0]);w.writeheader();w.writerows(rows)
    for r in rows: print(r)
print('Reports:',p)
PY
