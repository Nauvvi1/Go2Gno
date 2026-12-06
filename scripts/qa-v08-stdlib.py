#!/usr/bin/env python3
"""Independent large-code conversion probe. Does not execute third-party code or stdlib tests."""
import argparse,concurrent.futures,csv,json,pathlib,subprocess,time
p=argparse.ArgumentParser();p.add_argument('binary');p.add_argument('output');p.add_argument('--baseline');a=p.parse_args()
root=pathlib.Path(subprocess.check_output(['go','env','GOROOT'],text=True).strip());version=subprocess.check_output(['go','version'],text=True).strip();out=pathlib.Path(a.output).resolve();out.mkdir(parents=True,exist_ok=False)
packages='container/heap container/list container/ring encoding/ascii85 encoding/base32 encoding/base64 encoding/hex encoding/csv hash/adler32 hash/crc32 hash/crc64 path math/bits sort unicode/utf8 unicode/utf16 net/netip regexp/syntax compress/lzw compress/flate image/color image/draw text/tabwriter go/scanner go/token'.split()
bins={'current':str(pathlib.Path(a.binary).resolve())};
if a.baseline:bins['baseline']=str(pathlib.Path(a.baseline).resolve())
def run(item):
 label,package=item;src=root/'src'/package;dest=out/label/package.replace('/','_');dest.parent.mkdir(parents=True,exist_ok=True);start=time.monotonic();files=list(src.glob('*.go'));nlines=sum(len(f.read_bytes().splitlines()) for f in files);cmd=[bins[label],'convert','-packages','.','-out',str(dest),str(src)];code=None
 try:
  with dest.with_suffix('.log').open('wb') as f:code=subprocess.run(cmd,stdout=f,stderr=subprocess.STDOUT,timeout=60).returncode
 except subprocess.TimeoutExpired:code=124
 d=json.loads((dest/'go2gno-report.json').read_text()) if (dest/'go2gno-report.json').is_file() else {};row=dict(version=label,package=package,go_version=version,files=len(files),lines=nlines,code=code,errors=d.get('errors'),warnings=d.get('warnings'),changes=d.get('changes'),seconds=round(time.monotonic()-start,2));print(row,flush=True);return row
with concurrent.futures.ThreadPoolExecutor(3) as ex:rows=list(ex.map(run,[(v,p) for v in bins for p in packages]))
with (out/'summary.csv').open('w',newline='') as f:w=csv.DictWriter(f,fieldnames=rows[0]);w.writeheader();w.writerows(rows)
