#!/usr/bin/env python3
"""Check the existing Go2Gno API, optional live GnoVM and GitHub import."""
import argparse
import io
import json
import urllib.error
import urllib.request
import zipfile

p=argparse.ArgumentParser(description=__doc__)
p.add_argument('url')
p.add_argument('--validate',action='store_true',help='Run real passing and failing GnoVM checks (billable on Vercel)')
p.add_argument('--api-only',action='store_true')
p.add_argument('--github',action='store_true',help='Check public GitHub import (requires network)')
a=p.parse_args();base=a.url.rstrip('/')
def request(path,data=None,content_type='application/json'):
    headers={'Accept':'application/json'} if path.startswith('/api/') else {}
    if data is not None:
        headers['Content-Type']=content_type
        if not isinstance(data,bytes):data=json.dumps(data).encode()
    req=urllib.request.Request(base+path,data=data,headers=headers)
    try:
        with urllib.request.urlopen(req,timeout=180) as r:return r.read(),r.headers
    except urllib.error.HTTPError as e:raise SystemExit(f'FAIL {path}: HTTP {e.code}: {e.read(500).decode(errors="replace")}') from e
    except (OSError,urllib.error.URLError) as e:raise SystemExit(f'FAIL {path}: {e}') from e

def api(path,data=None):return json.loads(request(path,data)[0])
if not a.api_only:
    raw,_=request('/')
    if b'Go2Gno' not in raw:raise SystemExit('FAIL frontend')
    for path in ('/app.js','/style.css','/mark.svg'):
        body,h=request(path)
        if not body or 'text/html' in h.get('Content-Type',''):raise SystemExit('FAIL missing asset '+path)
    print('PASS frontend and assets')
health=api('/api/health')
if health.get('status')!='ok':raise SystemExit('FAIL API health')
print('PASS API health:',json.dumps(health,ensure_ascii=False))
files=[{'name':'main.go','content':'package demo\nfunc Clamp(v,lo,hi int) int {return min(max(v,lo),hi)}\n'}]
def convert(fs,validate=False):
    r=api('/api/convert',{'files':fs,'architecture':'auto','validate':validate})
    if r.get('errors')!=0 or not any(f.get('name','').endswith('.gno') for f in r.get('files',[])):raise SystemExit('FAIL conversion: '+json.dumps(r.get('diagnostics',r),ensure_ascii=False)[:2000])
    return r
r=convert(files);print('PASS conversion')
archive,_=request('/api/export',{'files':r['files']})
with zipfile.ZipFile(io.BytesIO(archive)) as z:
    if 'main.gno' not in z.namelist():raise SystemExit('FAIL ZIP export: missing main.gno')
print('PASS ZIP export')
buf=io.BytesIO()
with zipfile.ZipFile(buf,'w') as z:z.writestr('main.go',files[0]['content'])
imported=json.loads(request('/api/import/zip',buf.getvalue(),'application/zip')[0])
if imported.get('files')!=files:raise SystemExit('FAIL ZIP import: contents differ')
print('PASS ZIP import')
if a.github:
    r=api('/api/import/github',{'url':'https://github.com/iancoleman/strcase'})
    if not any(f.get('name','').endswith('.go') for f in r.get('files',[])):raise SystemExit('FAIL GitHub import')
    print('PASS GitHub import')
if a.validate:
    if not health.get('validator'):raise SystemExit('FAIL validation runner unavailable (configure sandbox image/auth or local Docker)')
    for passing in (True,False):
        expected='5' if passing else '99';marker='GO2GNO_SMOKE_EXPECTED_FAILURE'
        test={'name':'main_test.go','content':f'package demo\nimport "testing"\nfunc TestClamp(t *testing.T) {{ if Clamp(5,0,10)!={expected} {{t.Fatal("{marker}")}} }}\n'}
        v=convert(files+[test],True).get('validation') or {}
        if passing:
            if v.get('status')!='passed' or not v.get('testsPassed',0):raise SystemExit('FAIL GnoVM pass: '+json.dumps(v,ensure_ascii=False)[:2000])
            print('PASS GnoVM passing test:',v['testsPassed'],'test events')
        else:
            if v.get('status')!='failed' or not v.get('testsFailed',0) or marker not in v.get('output',''):raise SystemExit('FAIL GnoVM must detect a real failing test: '+json.dumps(v,ensure_ascii=False)[:2000])
            print('PASS GnoVM correctly detects failed test')
print('SMOKE PASS')
