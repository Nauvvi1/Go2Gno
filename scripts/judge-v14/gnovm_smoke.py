#!/usr/bin/env python3
"""Run bundled, already converted judge fixtures and compare exact main output."""
import argparse, hashlib, json, pathlib, re, subprocess, tempfile

def markers(case):
    token=hashlib.sha256(case.encode()).hexdigest()
    return (f'__JUDGE_BEGIN_{token}__'.encode(),f'__JUDGE_END_{token}__'.encode())

def extract(data, start, end):
    if data.count(start)!=1 or data.count(end)!=1: raise ValueError('Missing or ambiguous output markers')
    first=data.index(start)+len(start);last=data.index(end)
    if first>last:raise ValueError('Reversed markers')
    return data[first:last]

def main():
    P=argparse.ArgumentParser();P.add_argument('--replay',required=True);P.add_argument('--results',required=True);P.add_argument('--limit',type=int,default=0);P.add_argument('--ids',nargs='+');a=P.parse_args()
    root=pathlib.Path(a.replay).resolve();out=pathlib.Path(a.results).resolve();out.mkdir(parents=True,exist_ok=False)
    image='ghcr.io/gnolang/gno/gno:v1.8.1'
    subprocess.run(['docker','image','inspect',image],check=True,stdout=subprocess.DEVNULL)
    rows=[]
    for r in sorted(root.glob('*/row.json')):
        row=json.loads(r.read_text());case=row['id'];folder=r.parent
        if row['kind']!='positive' or (a.ids and case not in a.ids):continue
        if a.limit and len(rows)>=a.limit:break
        status='not_admitted';log=[]
        if row['status']=='passed':
            try:
                d=json.loads((folder/'response.json').read_text());start,end=markers(case)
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
                    test=p/'judge_main_test.gno';test.write_text('package main\nimport "testing"\nfunc TestJudgeMain(t *testing.T){print('+json.dumps(start.decode())+');main();print('+json.dumps(end.decode())+')}\n');test.chmod(0o666)
                    status='matched'
                    for pkg in sorted(set(packages)):
                        for action in ('lint','test'):
                            cmd=['docker','run','--rm','--pull=never','--network=none','--memory=512m','--memory-swap=512m','--cpus=1','--pids-limit=64','--cap-drop=ALL','--security-opt=no-new-privileges','--read-only','--tmpfs','/tmp:rw,noexec,nosuid,size=64m','--user=65534:65534','-e','HOME=/tmp','-e','GNOHOME=/tmp/gnohome','-e','GOMAXPROCS=2','--mount',f'type=bind,src={p},dst=/src','-w','/src/'+pkg,image,action,'.']
                            if action=='test':cmd.append('-v')
                            v=subprocess.run(cmd,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=90);log.append((f'{pkg} {action}\n').encode()+v.stdout)
                            if v.returncode or (pkg=='.' and action=='test' and not re.search(rb'--- PASS:\s+TestJudgeMain\b',v.stdout)):
                                status=action+'_failed_or_incomplete';break
                            if pkg=='.' and action=='test':
                                actual=extract(v.stdout,start,end);(out/(case+'.stdout')).write_bytes(actual)
                                if actual!=(folder/'original-output.txt').read_bytes():status='output_mismatch';break
                        if status!='matched':break
            except Exception as e:status='harness_failure';log.append(repr(e).encode())
        (out/(case+'.log')).write_bytes(b'\n'.join(log));rows.append({'id':case,'status':status,'go_status':row['status']});print(case,status,flush=True)
        (out/'summary.json').write_text(json.dumps(rows,indent=2))
    print('GnoVM exact output:',sum(r['status']=='matched' for r in rows),'/',len(rows))
    return 0 if rows and all(r['status']=='matched' for r in rows) else 1
if __name__=='__main__':raise SystemExit(main())
