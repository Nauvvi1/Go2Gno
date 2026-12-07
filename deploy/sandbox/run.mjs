// Only the trusted backend invokes this bridge. It accepts a staged project,
// not arbitrary commands. All submitted Gno is executed in a separate VM.
import { readdir, readFile, lstat } from 'node:fs/promises';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import { pathToFileURL } from 'node:url';
const ROOT='/vercel/sandbox/go2gno-src';
const MAX_BYTES=32*1024*1024;
const MAX_FILES=1502;
const safeRel=s=>typeof s==='string'&&s.length>0&&s.length<=1024&&!/[\\\x00-\x1f\x7f]/u.test(s)&&!s.startsWith('/')&&s.split('/').every(p=>p&&p!=='.'&&p!=='..');
async function collect(root){
 const files=[];let total=0;
 async function walk(rel){
  for(const name of (await readdir(path.join(root,rel))).sort()){
   const n=rel?`${rel}/${name}`:name;if(!safeRel(n))throw Error('unsafe staged path');
   const loc=path.join(root,n);const st=await lstat(loc);
   if(st.isDirectory()){await walk(n);continue;}
   if(!st.isFile()||st.size>MAX_BYTES-total||files.length>=MAX_FILES)throw Error('staged project exceeds limits');
   const content=await readFile(loc);total+=content.length;if(total>MAX_BYTES)throw Error('staged project exceeds limits');
   files.push({path:`${ROOT}/${n}`,content,mode:0o644});
  }
 }
 await walk('');return files;
}
const shell=`set -euo pipefail
# Gno command only; no uploaded shell is run. Fresh HOME per command.
work=$(mktemp -d /tmp/go2gno-home.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
export HOME="$work" GNOHOME="$work/gnohome" GNOROOT=/gnoroot GOMAXPROCS=2 GOMEMLIMIT=512MiB
ulimit -c 0
# Bound log bytes before they reach the SDK. A truncated writer cannot count as success.
set +e
/usr/bin/timeout --kill-after=2s "$1" /usr/bin/env -i HOME="$HOME" GNOHOME="$GNOHOME" GNOROOT="$GNOROOT" GOMAXPROCS=2 GOMEMLIMIT=512MiB PATH=/usr/bin:/bin /usr/bin/gno "\${@:2}" 2>&1 | /usr/bin/head -c 131073
st=("\${PIPESTATUS[@]}")
if [ "\${st[1]}" -ne 0 ]; then exit 125; fi
exit "\${st[0]}"`;

export async function execute(req, factory, config){
 const logLimit=Math.max(1024,Math.min(131072,Number(req.logLimit)||131072));
 let status='unavailable',packages=0,truncated=false;let output=Buffer.alloc(0);let sandbox;let stage='prepare';
 const add=s=>{const b=Buffer.from(s);const left=logLimit-output.length;if(b.length>left)truncated=true;if(left>0)output=Buffer.concat([output,b.subarray(0,left)]);};
 const budget=Math.min(70000,Number(req.budgetMs));const deadline=Date.now()+budget;
 if(!Number.isFinite(budget)||budget<1000||!path.isAbsolute(req.root)||!Array.isArray(req.dirs)||!req.dirs.length||req.dirs.length>12||new Set(req.dirs).size!==req.dirs.length||req.dirs.some(d=>d!=='.'&&!safeRel(d)))return {status,packages,output:'Invalid sandbox request.',truncated};
 const signal=AbortSignal.timeout(budget);
 const check=()=>{if(signal.aborted||Date.now()>=deadline)throw Error('deadline');};
 try{
  const files=await collect(req.root);const known=new Set(files.map(f=>f.path));
  if(req.dirs.some(d=>!known.has(`${ROOT}/${d==='.'?'':d+'/'}gnomod.toml`)))throw Error('missing package manifest');
  if(!config.image)throw Error('missing sandbox image');
  // No user-controlled image, credentials, network policy or command.
  stage='create';sandbox=await factory({name:`go2gno-${randomUUID()}`,image:config.image,persistent:false,networkPolicy:'deny-all',resources:{vcpus:1},timeout:Math.max(1000,Math.floor(deadline-Date.now())),signal,...config.auth});
  check();
  // Check that the provisioned image contains the same pinned toolchain.
  stage='toolchain';const version=await sandbox.runCommand({cmd:'/usr/bin/gno',args:['version'],signal});
  if(version.exitCode!==0||!/(^|\s)v?1\.8\.1(\s|$)/.test(await version.stdout()))throw Error('unexpected Gno version');
  // All files are regular, path-checked, and uploaded under a fresh directory.
  stage='staging';const dirs=new Set(files.map(f=>path.posix.dirname(f.path)));
  for(const group of Array.from({length:Math.ceil(dirs.size/100)},(_,i)=>[...dirs].slice(i*100,(i+1)*100))){
   check();const r=await sandbox.runCommand({cmd:'/usr/bin/mkdir',args:['-p','--',...group],signal});if(r.exitCode!==0)throw Error('sandbox staging failed');
  }
  let batch=[],size=0;
  for(const f of files){if(batch.length&&(size+f.content.length>1024*1024||batch.length>=100)){check();await sandbox.writeFiles(batch);batch=[];size=0;}batch.push(f);size+=f.content.length;}
  if(batch.length){check();await sandbox.writeFiles(batch);}
  stage='execution';status='passed';
  outer:for(const d of req.dirs){for(const action of ['lint','test']){
   check();const args=action==='test'?['test','.','-v']:['lint','.'];add(`\n$ gno ${args.join(' ')}   [${d}]\n`);
   const seconds=Math.max(1,Math.floor((deadline-Date.now())/1000)-1);
   const r=await sandbox.runCommand({cmd:'/bin/bash',args:['-c',shell,'go2gno',`${seconds}s`,...args],cwd:d==='.'?ROOT:`${ROOT}/${d}`,signal});
   add(await r.stdout());add(await r.stderr());
   if(r.exitCode!==0){status=r.exitCode===124||signal.aborted?'timeout':'failed';add(`\nGno exit status ${r.exitCode}\n`);break outer;}
  }packages++;}
 }catch(e){status=signal.aborted||Date.now()>=deadline?'timeout':'unavailable';add(status==='timeout'?'\nGno Sandbox deadline expired.\n':`\nGno Sandbox failed during ${stage}. Check image, OIDC, quotas and deployment logs.\n`);
  // Avoid logging SDK response bodies or tokens, or echoing private source.
  console.error('Go2Gno Sandbox infrastructure failure:',e?.constructor?.name||'Error');
 }finally{if(sandbox){try{await Promise.race([sandbox.stop(),new Promise((_,reject)=>{const t=setTimeout(()=>reject(Error('cleanup deadline')),2500);t.unref();})]);}catch{console.error('Go2Gno Sandbox cleanup failed; session timeout will stop it.');}}}
 return {status,packages,output:output.toString('utf8'),truncated};
}

async function main(){
 let data='';for await(const chunk of process.stdin){data+=chunk;if(data.length>65536)throw Error('bridge input limit');}
 const req=JSON.parse(data);const {Sandbox}=await import('@vercel/sandbox');
 const auth=process.env.VERCEL_OIDC_TOKEN?{}:{token:process.env.VERCEL_TOKEN,teamId:process.env.VERCEL_TEAM_ID,projectId:process.env.VERCEL_PROJECT_ID};
 const res=await execute(req,options=>Sandbox.create(options),{image:process.env.GO2GNO_SANDBOX_IMAGE,auth});
 process.stdout.write(JSON.stringify(res));
}
if(process.argv[1]&&import.meta.url===pathToFileURL(path.resolve(process.argv[1])).href)main().catch(()=>{console.error('Go2Gno Sandbox bridge startup failed.');process.exitCode=1;});
