"""Execute migrated *bundled trusted fixtures only* under Go and record GnoVM results separately."""
import csv,json,os,pathlib,re,subprocess,sys,tempfile
root=pathlib.Path(__file__).resolve().parents[1]
out=pathlib.Path(sys.argv[1]).resolve()
rows=[]
fixture_root=pathlib.Path(sys.argv[2]).resolve() if len(sys.argv)>2 else root/'examples/mass_v07'
with (fixture_root/'manifest.tsv').open() as f:
    fixtures=list(csv.DictReader(f,delimiter='\t'))
for fixture in fixtures:
    name=fixture['fixture']; expected=int(fixture['tests']); folder=out/name
    report=folder/'go2gno-report.json'
    d=json.loads(report.read_text()) if report.exists() else {}
    v=d.get('validation',{})
    row=dict(fixture=name,expected=expected,errors=d.get('errors',''),warnings=d.get('warnings',''),changes=d.get('changes',''),go_passed=0,go_failed=0,go_status='blocked',gno_status=v.get('status','no_report'),gno_passed=v.get('testsPassed',0),gno_failed=v.get('testsFailed',0),gno_skipped=v.get('testsSkipped',0))
    if report.exists() and d.get('errors')==0:
        with tempfile.TemporaryDirectory(prefix='go2gno-fixture-') as tmp:
            p=pathlib.Path(tmp)
            for source in folder.rglob('*.gno'):
                relative=source.relative_to(folder)
                if any(x.startswith('_') for x in relative.parts):continue
                target=(p/relative).with_suffix('.go');target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(source.read_bytes())
            manifest=(folder/'gnomod.toml').read_text()
            module=re.search(r'^module\s*=\s*"([^"\n]+)"',manifest,re.M).group(1)
            (p/'go.mod').write_text('module '+module+'\n\ngo 1.23\n')
            try:
                build=subprocess.run(['go','build','./...'],cwd=p,env={**os.environ,'GOPROXY':'off','GOSUMDB':'off','GOWORK':'off','GOTOOLCHAIN':'local'},stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=120)
                (out/(name+'.migrated-build.log')).write_bytes(build.stdout)
                result=subprocess.run(['go','test','-count=1','-json','./...'],cwd=p,env={**os.environ,'GOPROXY':'off','GOSUMDB':'off','GOWORK':'off','GOTOOLCHAIN':'local'},stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=120)
                raw=result.stdout;code=result.returncode or build.returncode
            except subprocess.TimeoutExpired as e:
                raw=e.stdout or b'';code=124
            (out/(name+'.migrated-go.jsonl')).write_bytes(raw)
            for line in raw.splitlines():
                try:event=json.loads(line)
                except ValueError:continue
                if event.get('Test') and event.get('Action') in ('pass','fail'):
                    row['go_'+('passed' if event['Action']=='pass' else 'failed')]+=1
            row['go_status']='passed' if code==0 and row['go_passed']==expected else 'failed'
    rows.append(row)
    print(name,row['go_status'],f"Go {row['go_passed']}/{expected}", 'GnoVM',row['gno_status'],flush=True)
with (out/'summary.csv').open('w',newline='') as f:
    w=csv.DictWriter(f,fieldnames=rows[0]);w.writeheader();w.writerows(rows)
print('Migrated Go tests:',sum(r['go_passed'] for r in rows),'/',sum(r['expected'] for r in rows))
print('GnoVM passed:',sum(r['gno_passed'] or 0 for r in rows))
print('Reports:',out)
if any(r['go_status']!='passed' for r in rows):sys.exit(1)
if os.environ.get('GO2GNO_QA_OFFLINE')!='1' and any(r['gno_status']!='passed' or r['gno_passed']!=r['expected'] or r['gno_failed'] or r['gno_skipped'] for r in rows):sys.exit(2)
