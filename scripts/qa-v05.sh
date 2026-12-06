#!/usr/bin/env bash
# Fetch the same archived commits; full project and targeted profiles are separate.
# Serial execution bounds CPU, downloads and the official GnoVM container load.
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/v05-$(date -u +%Y%m%dT%H%M%SZ)}"
if [[ -e "$out" ]]; then echo "Choose a new results directory: $out" >&2; exit 1; fi
mkdir -p "$out/sources" "$out/full" "$out/targeted" || exit 1
out="$(cd "$out" && pwd)"
go build -o "$out/go2gno" ./cmd/go2gno || exit 1
bin="$out/go2gno"
if ! docker image inspect ghcr.io/gnolang/gno/gno:v1.8.1 >/dev/null 2>&1; then
  echo 'Docker image not detected. Run: docker pull ghcr.io/gnolang/gno/gno:v1.8.1' >&2
  echo 'Validation may be unavailable; the runner will still save actual reports.' >&2
fi
run() {
  local dest="$1"; shift
  printf '\n%s\n' "${dest#$out/}"
  if "$bin" convert -validate -validator docker -out "$dest" "$@" >"$dest.log" 2>&1; then
    echo 'Command succeeded; inspect actual test counts and exclusions.'
  else
    echo 'Blocked, failed or unavailable; inspect the saved report/log.'
  fi
  tail -n 4 "$dest.log"
}
while read -r repo rev; do
  name="${repo//\//_}"; snapshot="$out/sources/$name.zip"
  run "$out/full/$name" -revision "$rev" -save-source "$snapshot" "https://github.com/$repo"
  if [[ ! -s "$snapshot" ]]; then echo "No source snapshot for $repo; targeted run omitted."; continue; fi
  case "$repo" in
   iancoleman/strcase) run "$out/targeted/$name" -packages . -exclude-tests concurrency_test.go "$snapshot" ;;
   cespare/xxhash) run "$out/targeted/$name" -packages . -build-tags appengine,purego -exclude-functions xxhash_test.go:TestAllocs,xxhash_test.go:testAllocs "$snapshot" ;;
   tidwall/pretty)
      # Keep the original suite in the full report. Add a separately labelled
      # functional smoke test for the migrated production subset.
      run "$out/targeted/${name}_original_subset" -packages . -exclude-functions pretty_test.go:j,pretty_test.go:assertEqual,pretty_test.go:TestPretty,pretty_test.go:TestUgly,pretty_test.go:TestRandom,pretty_test.go:TestBig,pretty_test.go:u,pretty_test.go:TestUglyInPlaceEscapedStrings,pretty_test.go:BenchmarkJSONIndent,pretty_test.go:BenchmarkJSONCompact "$snapshot"
      smoke="$out/sources/${name}_smoke.zip"
      python3 - "$snapshot" "$smoke" <<'PY'
import sys,zipfile
source,target=sys.argv[1:]
with zipfile.ZipFile(source) as src,zipfile.ZipFile(target,'w',zipfile.ZIP_DEFLATED) as dst:
    for i in src.infolist(): dst.writestr(i,src.read(i.filename))
    name='go2gno_smoke_test.go'
    assert name not in src.namelist()
    dst.writestr(name,r'''package pretty
import "testing"
func TestGo2GnoSmoke(t *testing.T) {
    if got:=string(Ugly([]byte(`{ "b": 2, "a": 1 }`))); got!=`{"b":2,"a":1}` {t.Errorf("Ugly: %s",got)}
    opts:=&Options{Width:80,Indent:"  ",SortKeys:true}
    if got:=string(Ugly(PrettyOptions([]byte(`{"b":2,"a":1}`),opts)));got!=`{"a":1,"b":2}` {t.Errorf("Sort: %s",got)}
    if got:=string(Ugly(PrettyOptions([]byte(`{"z":2,"\\u0061":1}`),opts)));got!=`{"\\u0061":1,"z":2}` {t.Errorf("Escaped key: %s",got)}
}
''')
PY
      run "$out/targeted/$name" -packages . -exclude-tests pretty_test.go "$smoke" ;;
   gosimple/slug) run "$out/targeted/$name" -packages . -fetch-deps -save-source "$out/sources/${name}_bundled.zip" "$snapshot" ;;
   deckarep/golang-set|tidwall/btree) run "$out/targeted/$name" -packages . -closed-world -prune-unused-generics "$snapshot" ;;
   samber/lo) run "$out/targeted/${name}_offline" -packages . -closed-world -prune-unused-generics "$snapshot"; run "$out/targeted/$name" -packages . -closed-world -prune-unused-generics -fetch-deps -save-source "$out/sources/${name}_bundled.zip" "$snapshot" ;;
   dustin/go-humanize|shopspring/decimal) run "$out/targeted/$name" -packages . -skip-tests "$snapshot" ;;
  esac
done <<'REPOS'
iancoleman/strcase 531aaa4
cespare/xxhash ab37246
tidwall/pretty 30c639c
gosimple/slug 62efd7f
dustin/go-humanize 056ccdc
shopspring/decimal a5eee10
deckarep/golang-set 20c6d8d
tidwall/btree 58eb5f5
samber/lo 3eb49e0
REPOS
run "$out/targeted/advanced_fixture" ./examples/advanced
run "$out/targeted/v05_fixture" ./examples/v05
python3 - "$out" <<'PY'
import json,csv,pathlib,sys
root=pathlib.Path(sys.argv[1]); rows=[]
for profile in ('full','targeted'):
    for log in sorted((root/profile).glob('*.log')):
        report=log.with_suffix('')/'go2gno-report.json'
        d=json.loads(report.read_text()) if report.exists() else {}
        v=d.get('validation',{})
        rows.append(dict(profile=profile,project=log.stem,revision=d.get('sourceRevision',''),changes=d.get('changes',''),source_errors=d.get('sourceErrors',''),test_errors=d.get('testErrors',''),warnings=d.get('warnings',''),validation=v.get('status','no_report'),tests_passed=v.get('testsPassed',''),tests_failed=v.get('testsFailed',''),tests_skipped=v.get('testsSkipped',''),excluded_files=len(d.get('excluded',[]) or []),excluded_functions=len(d.get('excludedFunctions',[]) or [])))
with (root/'summary.csv').open('w',newline='') as f:
    if rows:
        w=csv.DictWriter(f,fieldnames=rows[0]);w.writeheader();w.writerows(rows)
for r in rows: print(r['profile'],r['project'],r['validation'],'source/test errors:',r['source_errors'],r['test_errors'],'tests:',r['tests_passed'])
print('Reports:',root)
PY
