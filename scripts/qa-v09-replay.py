#!/usr/bin/env python3
"""Offline conversion-only replay from saved QA snapshots; never execute third-party code."""
import argparse, concurrent.futures, csv,json,pathlib,subprocess,time
p=argparse.ArgumentParser();p.add_argument('binary');p.add_argument('sources');p.add_argument('output');p.add_argument('--baseline');a=p.parse_args()
root=pathlib.Path(a.sources).resolve();out=pathlib.Path(a.output).resolve();out.mkdir(parents=True,exist_ok=False)
profiles={
'iancoleman_strcase':('iancoleman_strcase.zip',['-packages','.','-exclude-tests','concurrency_test.go']),
'cespare_xxhash':('cespare_xxhash.zip',['-packages','.','-build-tags','appengine,purego','-exclude-functions','xxhash_test.go:TestAllocs,xxhash_test.go:testAllocs']),
 'tidwall_pretty_original_subset':('tidwall_pretty.zip',['-packages','.','-exclude-functions','pretty_test.go:j,pretty_test.go:assertEqual,pretty_test.go:TestPretty,pretty_test.go:TestUgly,pretty_test.go:TestRandom,pretty_test.go:TestBig,pretty_test.go:u,pretty_test.go:TestUglyInPlaceEscapedStrings,pretty_test.go:BenchmarkJSONIndent,pretty_test.go:BenchmarkJSONCompact']),
'gosimple_slug':('gosimple_slug_bundled.zip',['-packages','.']),
'dustin_go-humanize':('dustin_go-humanize.zip',['-packages','.','-skip-tests']),
'shopspring_decimal':('shopspring_decimal.zip',['-packages','.','-skip-tests']),
'deckarep_golang-set':('deckarep_golang-set.zip',['-packages','.','-closed-world','-prune-unused-generics']),
 'tidwall_btree':('tidwall_btree.zip',['-packages','.','-closed-world','-prune-unused-generics']),
 'samber_lo':('samber_lo_bundled.zip',['-packages','.','-closed-world','-prune-unused-generics'])}
bins={'current':str(pathlib.Path(a.binary).resolve())}
if a.baseline:bins['baseline']=str(pathlib.Path(a.baseline).resolve())
for src,_ in profiles.values():
 if not (root/src).is_file():raise SystemExit('Missing snapshot: '+src)
def run(pair):
 version,name=pair;src,flags=profiles[name];dest=out/version/name;dest.parent.mkdir(exist_ok=True,parents=True);start=time.monotonic()
 with dest.with_suffix('.log').open('wb') as log:
  try:rc=subprocess.run([bins[version],'convert','-out',str(dest),*flags,str(root/src)],stdout=log,stderr=subprocess.STDOUT,timeout=180).returncode
  except subprocess.TimeoutExpired:rc=124
 report=dest/'go2gno-report.json';d=json.loads(report.read_text()) if report.exists() else {};r=dict(version=version,project=name,revision=d.get('sourceRevision',''),status=d.get('validation',{}).get('status','no_report'),errors=d.get('errors'),source_errors=d.get('sourceErrors'),test_errors=d.get('testErrors'),warnings=d.get('warnings'),changes=d.get('changes'),exit=rc,seconds=round(time.monotonic()-start,2));print(r,flush=True);return r
with concurrent.futures.ThreadPoolExecutor(2) as ex:rows=list(ex.map(run,[(v,n) for v in bins for n in profiles]))
with (out/'summary.csv').open('w',newline='') as f:w=csv.DictWriter(f,fieldnames=rows[0]);w.writeheader();w.writerows(rows)
if any(x['errors'] is None for x in rows):raise SystemExit('Replay incomplete')
