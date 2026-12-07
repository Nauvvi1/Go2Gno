#!/usr/bin/env python3
"""Validate already-converted trusted judge fixtures, without re-converting.
This preserves executable-mode decisions. Docker execution is isolated; no
output-equivalence claim is made by this smoke test.
"""
import argparse, csv, json, pathlib, re, subprocess, tempfile
from cases import CASES
P=argparse.ArgumentParser();P.add_argument('--replay',required=True);P.add_argument('--results',required=True);P.add_argument('--limit',type=int,default=0);P.add_argument('--ids',nargs='*');a=P.parse_args()
root=pathlib.Path(a.replay).resolve();out=pathlib.Path(a.results).resolve();out.mkdir(parents=True,exist_ok=False)
image='ghcr.io/gnolang/gno/gno:v1.8.1'
subprocess.run(['docker','image','inspect',image],check=True,stdout=subprocess.DEVNULL)
rows=[]
for c in CASES:
 if c['kind']!='positive' or (a.ids and c['id'] not in a.ids):continue
 folder=root/c['id'];r=folder/'row.json'
 if not r.is_file() or json.loads(r.read_text())['status']!='passed':continue
 if a.limit and len(rows)>=a.limit:break
 d=json.loads((folder/'response.json').read_text());status='not_proven';log=[]
 try:
  with tempfile.TemporaryDirectory(prefix='judge-gno-') as tmp:
   p=pathlib.Path(tmp);p.chmod(0o777);packages=[]
   for f in d['files']:
    rel=pathlib.PurePosixPath(f['name'])
    if rel.is_absolute() or '..' in rel.parts:raise ValueError('Unsafe path')
    if any(x.startswith('_') for x in rel.parts):continue
    dest=p/rel;dest.parent.mkdir(parents=True,exist_ok=True);dest.write_text(f['content']);dest.chmod(0o666)
    if rel.name=='gnomod.toml':packages.append(str(rel.parent))
   for q in p.rglob('*'):
    if q.is_dir():q.chmod(0o777)
   if '.' not in packages:raise ValueError('Root package missing')
   if not any(re.search(r'(?m)^package\s+main\b',f.read_text()) for f in p.glob('*.gno')):raise ValueError('Root is not main')
   test=p/'judge_main_test.gno';test.write_text('package main\nimport "testing"\nfunc TestJudgeMain(t *testing.T){main()}\n');test.chmod(0o666)
   status='executed'
   for pkg in sorted(set(packages)):
    for action in ('lint','test'):
     cmd=['docker','run','--rm','--pull=never','--network=none','--memory=512m','--memory-swap=512m','--cpus=1','--pids-limit=64','--cap-drop=ALL','--security-opt=no-new-privileges','--read-only','--tmpfs','/tmp:rw,noexec,nosuid,size=64m','--user=65534:65534','-e','HOME=/tmp','-e','GNOHOME=/tmp/gnohome','-e','GOMAXPROCS=2','--mount',f'type=bind,src={p},dst=/src','-w','/src/'+pkg,image,action,'.']
     if action=='test':cmd.append('-v')
     v=subprocess.run(cmd,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=90,text=True,errors='replace');log.append(f'{pkg} {action}\n{v.stdout}')
     if v.returncode or (pkg=='.' and action=='test' and not re.search(r'--- PASS:\s+TestJudgeMain\b',v.stdout)):
      status=action+'_failed_or_incomplete';break
    if status!='executed':break
 except Exception as e:status='harness_failure';log.append(repr(e))
 (out/(c['id']+'.log')).write_text('\n'.join(log));rows.append({'id':c['id'],'status':status});print(c['id'],status,flush=True)
 (out/'summary.json').write_text(json.dumps(rows,indent=2))
print('GnoVM main execution:',sum(r['status']=='executed' for r in rows),'/',len(rows))
raise SystemExit(0 if rows and all(r['status']=='executed' for r in rows) else 1)
