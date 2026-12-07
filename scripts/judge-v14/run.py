#!/usr/bin/env python3
"""Reproducible black-box HTTP audit. Runs only the bundled, trusted corpus.
Use with an unchanged Go2Gno server on loopback, validator off. No GnoVM claims.
"""
import argparse, concurrent.futures, json, os, pathlib, re, subprocess, time, urllib.request, urllib.error, sys, tempfile
from cases import CASES
P=argparse.ArgumentParser();P.add_argument('--ids',nargs='+');P.add_argument('--fresh',action='store_true');P.add_argument('--api-catalog',action='store_true');P.add_argument('--url',default='http://127.0.0.1:18089');P.add_argument('--results',default='results');P.add_argument('--start',type=int,default=0);P.add_argument('--end',type=int,default=None);P.add_argument('--workers',type=int,default=4);P.add_argument('--conversion-only',action='store_true');args=P.parse_args();root=pathlib.Path(args.results).resolve();root.mkdir(parents=True,exist_ok=True)
(root/'go-version.txt').write_bytes(subprocess.check_output(['go','version']))
with urllib.request.urlopen(args.url+'/api/health',timeout=10) as h:(root/'health.json').write_bytes(h.read())
env={**os.environ,'GOPROXY':'off','GOSUMDB':'off','GOWORK':'off','GOTOOLCHAIN':'local','GOMAXPROCS':'2','GOFLAGS':'-p=2'}
def run_go(p):
 try:
  q=subprocess.run(['go','run','.'],cwd=p,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=40)
  return q.returncode,q.stdout
 except subprocess.TimeoutExpired as e:return 124,(e.stdout or b'')+b'\nTIMEOUT'
def post(files):
 req=urllib.request.Request(args.url+'/api/convert',data=json.dumps({'files':[{'name':k,'content':v} for k,v in files.items()]}).encode(),headers={'Content-Type':'application/json'})
 try:
  with urllib.request.urlopen(req,timeout=50) as r:return r.status,json.loads(r.read())
 except urllib.error.HTTPError as e:
  try:return e.code,json.loads(e.read())
  except Exception:return e.code,{}
def run(c):
 p=root/c['id'];p.mkdir(exist_ok=True);(p/'input.json').write_text(json.dumps(c,indent=2,ensure_ascii=False));t=time.monotonic();row={k:c[k] for k in ('id','group','kind')}
 try:
  code,d=post(c['files']);(p/'response.json').write_text(json.dumps(d,ensure_ascii=False,indent=2));row.update(http=code,errors=d.get('errors'),warnings=d.get('warnings'),architecture=d.get('architecture'),rules=sorted(set(x['rule'] for x in d.get('diagnostics',[]) if x['severity']=='error')))
  if c['kind']=='negative':row['status']='rejected' if code in (400,413,422) or (code==200 and (d.get('errors') or 0)>0) else 'accepted_negative' if code==200 else 'http_failure';return row
  if args.conversion_only:row['status']='converted' if code==200 and d.get('errors')==0 else 'blocked';return row
  # Original always executed even when conversion is blocked, so invalid fixture is not mistaken for failure.
  with tempfile.TemporaryDirectory(prefix='judge-') as tmp:
   tmp=pathlib.Path(tmp);original=tmp/'original';original.mkdir();migrated=tmp/'migrated';migrated.mkdir()
   for k,v in c['files'].items():
    f=original/k;f.parent.mkdir(parents=True,exist_ok=True);f.write_text(v)
   if not (original/'go.mod').exists():(original/'go.mod').write_text('module example.invalid/stress\n\ngo 1.23\n')
   rc,output=run_go(original);(p/'original-output.txt').write_bytes(output);row['original_exit']=rc
   if rc!=0:row['status']='invalid_fixture' if rc!=124 else 'original_timeout';return row
   if code!=200 or d.get('errors')!=0:row['status']='blocked' if code==200 else 'http_failure';return row
   module=d['module'];(migrated/'go.mod').write_text('module '+module+'\n\ngo 1.23\n')
   for item in d['files']:
    name=pathlib.PurePosixPath(item['name'])
    if name.suffix!='.gno' or any(k.startswith('_') for k in name.parts):continue
    f=migrated/name.with_suffix('.go');f.parent.mkdir(parents=True,exist_ok=True);f.write_text(item['content'])
   rc,actual=run_go(migrated);(p/'migrated-output.txt').write_bytes(actual);row['migrated_exit']=rc;row['same_output']=actual==output
   row['status']='passed' if rc==0 and actual==output else 'output_mismatch' if rc==0 else 'migrated_failure'
  return row
 except Exception as e:row['status']='harness_failure';row['exception']=repr(e);return row
 finally:row['seconds']=round(time.monotonic()-t,3);(p/'row.json').write_text(json.dumps(row,indent=2))
if args.api_catalog:
 CASES=json.loads(pathlib.Path(__file__).with_name('api_cases.json').read_text());args.conversion_only=True
if args.fresh:
 from cases_new import CASES
if args.ids:CASES=[c for c in CASES if c['id'] in args.ids]
with concurrent.futures.ThreadPoolExecutor(args.workers) as ex:
 for row in ex.map(run,CASES[args.start:args.end]):print(row['id'],row['status'],flush=True)
