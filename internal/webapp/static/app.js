'use strict';
const $ = id => document.getElementById(id);
const limits={files:500,source:10*1024*1024,archive:32*1024*1024};
const encoder=new TextEncoder();
const supportedFile=n=>n.endsWith('.go')||/^(go\.mod|go\.sum|go2gno-source\.json|licen[cs]e(?:[.-].*)?|copying(?:[.-].*)?|notice(?:[.-].*)?)$/i.test(n.split('/').pop());
const largeProject=()=>files.length>50 || files.reduce((n,f)=>n+encoder.encode(f.content).length,0)>512*1024; 
const svg = n => `<svg aria-hidden="true"><use href="#i-${n}"/></svg>`;
const esc = s => String(s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const examples = [
 {name:'Min, max and clamp',desc:'Modern built-ins with typed helpers',files:[{name:'main.go',content:`package utils

// Clamp limits a value to the given interval.
func Clamp(v, lo, hi int) int {
    return min(max(v, lo), hi)
}

const Maximum = max(10, 25, 50)
`}]},
 {name:'Generic library migration',desc:'slices and maps without generic declarations',files:[{name:'collections.go',content:`package collections

import (
    "slices"
    "maps"
)

func Prepare(values []int) []int {
    out := slices.Clone(values)
    slices.Reverse(out)
    return out
}

func Contains(values []int, target int) bool {
    return slices.Contains(values, target)
}

func CopyScores(scores map[string]int) map[string]int {
    return maps.Clone(scores)
}
`}]},
 {name:'Clear collections',desc:'Preserve slice length and map identity',files:[{name:'clear.go',content:`package collections

func Reset(scores map[string]int, values []int) {
    clear(scores)
    clear(values)
}
`}]},
 {name:'Multi-file package',desc:'Source files and tests in one export',files:[{name:'math.go',content:`package mathutil

func Clamp(x, lo, hi int) int {
    return min(max(x, lo), hi)
}
`},{name:'math_test.go',content:`package mathutil

import "testing"

func TestClamp(t *testing.T) {
    if Clamp(20, 1, 10) != 10 {
        t.Fatal("unexpected result")
    }
}
`}]},
 {name:'Unsupported constructs',desc:'Honest diagnostics for concurrency and generics',files:[{name:'worker.go',content:`package worker

func Identity[T any](v T) T {
    return v
}

func Start() chan int {
    ch := make(chan int)
    go func() { ch <- 42 }()
    return ch
}
`}]}
];
let files=structuredClone(examples[0].files),active=0,result=null,modulePath='',architecture='auto',buildTags=[],skipTests=false,excludeTests=[],rev=0,timer=null,controller=null,toastTimer=null,requestActive=false,validatorReady=false;
const source=$('source'), output=$('output');
function toast(s){$('toast').textContent=s;$('toast').hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>$('toast').hidden=true,4200)}
const kw=new Set('break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var'.split(' '));
const builtin=new Set('append cap clear close complex copy delete imag len make max min new panic print println real recover true false nil iota'.split(' '));
const typ=new Set('any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr'.split(' '));
// Lex the entire document so block comments and raw strings retain their color across lines.
function syntax(code){const re=/(\/\/[^\n]*|\/\*[\s\S]*?(?:\*\/|$)|`[^`]*(?:`|$)|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|\b(?:0[xX][\da-fA-F_]+|0[bB][01_]+|\d[\d_]*(?:\.\d[\d_]*)?(?:[eE][+-]?\d+)?)\b|\b[A-Za-z_][A-Za-z0-9_]*\b)/g;let lines=[''],last=0;function add(t,cl=''){const split=t.split('\n');for(let i=0;i<split.length;i++){if(i)lines.push('');if(split[i])lines[lines.length-1]+=cl?`<span class="${cl}">${esc(split[i])}</span>`:esc(split[i])}}for(const m of code.matchAll(re)){add(code.slice(last,m.index));const t=m[0];let cl='';if(t.startsWith('//')||t.startsWith('/*'))cl='comment';else if(/^["'`]/.test(t))cl='str';else if(/^\d/.test(t))cl='num';else if(kw.has(t))cl='kw';else if(builtin.has(t))cl='builtin';else if(typ.has(t))cl='type';add(t,cl);last=m.index+t.length}add(code.slice(last));return lines}
function draw(which){let el=which==='src'?source:output, pre=$(which+'-highlight'),g=$(which+'-gutter');let levels=new Map();if(which==='src'&&result){for(const d of result.diagnostics){if(d.file!==files[active]?.name)continue;const level={change:1,warning:2,error:3}[d.severity]||0;if(level>(levels.get(d.line)?.level||0))levels.set(d.line,{level,severity:d.severity,message:d.message})}}const lines=syntax(el.value);pre.innerHTML=lines.map((l,i)=>`<span class="code-line${levels.has(i+1)?' line-'+levels.get(i+1).severity:''}">${l||' '}</span>`).join('\n')+'\n';g.innerHTML=lines.map((_,i)=>`<div class="${levels.get(i+1)?.severity||''}" title="${esc(levels.get(i+1)?.message||'')}">${i+1}</div>`).join('');sync(which);const count=lines.length;$(which+'-stats').textContent=`${count} ${count===1?'line':'lines'} · ${new TextEncoder().encode(el.value).length} bytes`}
function sync(which){const el=which==='src'?source:output;$(which+'-highlight').scrollTop=el.scrollTop;$(which+'-highlight').scrollLeft=el.scrollLeft;$(which+'-gutter').scrollTop=el.scrollTop}
source.addEventListener('scroll',()=>sync('src'));output.addEventListener('scroll',()=>sync('out'));
function tabs(){ $('filebar').hidden=false;$('file-tabs').replaceChildren();files.forEach((f,i)=>{const b=document.createElement('button');b.className='tab'+(active===i?' active':'');b.innerHTML=svg('file')+`<span>${esc(f.name)}</span>`;b.title=f.name;b.addEventListener('click',()=>selectFile(i));$('file-tabs').append(b)})}
function selectFile(i){active=i;source.value=files[i].content;$('source-name').textContent=files[i].name;source.scrollTop=0;source.scrollLeft=0;tabs();draw('src');if(result){const name=files[i].name.replace(/\.go$/,'.gno');if(result.files.some(f=>f.name===name))$('output-files').value=name;showOutput()}}
function setFiles(fs){if(!fs.length)throw Error('No supported source files found');files=fs;modulePath='';architecture='auto';buildTags=[];excludeTests=[];active=Math.max(0,files.findIndex(f=>f.name.endsWith('.go')));result=null;selectFile(active);invalidate(true)}
function setStatus(title,sub,kind='',icon='clock'){const box=$('report');box.className='report '+kind;$('report-title').textContent=title;$('report-subtitle').textContent=sub;box.querySelector('.report-icon').innerHTML=svg(icon)}
function clearResult(){result=null;output.value='';$('output-files').replaceChildren(new Option('No output',''));draw('out');$('out-stats').textContent='Awaiting conversion';$('diagnostics').replaceChildren();$('report-count').textContent='';$('validation-details').hidden=true;buttons();draw('src')}
function buttons(){const has=!!result?.files?.length;$('copy').disabled=!has||!output.value;$('copy-icon').disabled=$('copy').disabled;$('download').disabled=!has;$('convert').disabled=requestActive;$('validate').disabled=requestActive}
function invalidate(force=false){rev++;if(controller)controller.abort();requestActive=false;clearTimeout(timer);clearResult();setStatus('Source updated',$('live').checked||force?'Preparing conversion…':'Press Convert to update the result.');if(largeProject()){ $('live').checked=false; setStatus('Large project ready','Automatic conversion paused. Press Convert to run the project.'); return } if($('live').checked||force)timer=setTimeout(()=>convert(false),350)}
source.addEventListener('input',()=>{files[active].content=source.value;draw('src');invalidate()});source.addEventListener('keydown',e=>{if(e.key==='Tab'){e.preventDefault();source.setRangeText('    ',source.selectionStart,source.selectionEnd,'end');source.dispatchEvent(new Event('input'))}if((e.ctrlKey||e.metaKey)&&e.key==='Enter'){e.preventDefault();convert(false)}});
async function api(url,body,signal){const res=await fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal});if(!res.ok){let msg;try{msg=(await res.json()).error}catch{}throw Error(msg||`Request failed (${res.status})`)}return await res.json()}
async function convert(validate=false){clearTimeout(timer);if(files.length>limits.files||files.reduce((n,f)=>n+encoder.encode(f.content).length,0)>limits.source){setStatus('Project limit exceeded','Maximum 500 files and 10 MiB of source.','bad','alert');return;}if(controller)controller.abort();const ticket=++rev;controller=new AbortController();requestActive=true;buttons();setStatus(validate?'Validating with Gno':'Converting source',validate?'Running the official toolchain in an isolated container.':'Parsing syntax and analyzing types.','busy','refresh');try{const data=await api('/api/convert',{files,module:modulePath,architecture,buildTags,validate,skipTests,excludeTests},controller.signal);if(ticket!==rev)return;result=data;renderResult()}catch(e){if(e.name==='AbortError'||ticket!==rev)return;clearResult();setStatus('Conversion failed',e.message,'bad','alert')}finally{if(ticket===rev){requestActive=false;buttons()}}}
function showOutput(){const f=result?.files.find(x=>x.name===$('output-files').value);output.value=f?.content||'';output.scrollTop=0;output.scrollLeft=0;draw('out');buttons()}
function renderResult(){let r=result,previous=$('output-files').value;const select=$('output-files');select.replaceChildren();for(const f of r.files)select.add(new Option(f.name,f.name));const target=files[active].name.replace(/\.go$/,'.gno');select.value=r.files.some(f=>f.name===target)?target:r.files.some(f=>f.name===previous)?previous:r.files[0]?.name||'';showOutput();draw('src');const v=r.validation;let title='Conversion complete · not validated',kind='warn',icon='info';if(r.errors){title='Manual migration required';kind='bad';icon='alert'}else if(v.status==='failed'||v.status==='timeout'){title='Gno validation did not pass';kind='bad';icon='alert'}else if(v.status==='passed'){title=r.warnings?'Gno validation passed · review required':'Gno validation passed';kind=r.warnings?'warn':'good';icon=r.warnings?'info':'circlecheck'}else if(r.warnings||v.status==='unavailable'||v.status==='busy'){title='Conversion complete · review required';kind='warn';icon='alert'}let note=`${r.changes} ${r.changes===1?'transformation':'transformations'} · ${r.warnings} warnings · ${r.errors} errors (source ${r.sourceErrors||0}, tests ${r.testErrors||0})`;if(r.architecture)note+=' · '+(r.architecture==='realm'?'Realm':'Pure package');if(!v.outputTruncated&&(v.testsPassed||v.testsFailed||v.testsSkipped))note+=` · Tests: ${v.testsPassed||0} passed, ${v.testsFailed||0} failed, ${v.testsSkipped||0} skipped`;if(r.excluded?.length)note+=` · ${r.excluded.length} excluded`;const vText={passed:'Official lint and tests passed',not_requested:'Gno validation not run',unavailable:'Gno validator unavailable',blocked:'Validation blocked by migration errors',failed:'Official toolchain reported a failure',timeout:'Validation timed out',busy:'Validator is busy'};setStatus(title,note+' · '+(vText[v.status]||v.status),kind,icon);$('report-count').textContent=r.files.filter(f=>f.name.endsWith('.gno')).length+' Gno files';$('diagnostics').replaceChildren();if(r.diagnosticGroups?.length){const summary=document.createElement('details');summary.className='diag-summary';const title=document.createElement('summary');title.textContent='Diagnostic groups · '+r.diagnosticGroups.length+' rules';summary.append(title);for(const g of r.diagnosticGroups){const line=document.createElement('div');line.textContent=`${g.severity} · ${g.rule} · ${g.count}`;summary.append(line)}$('diagnostics').append(summary)}let offset=0; const addDiagnostics=()=>{ const old=$('diag-more');if(old)old.remove();for(const d of r.diagnostics.slice(offset,offset+250)){const b=document.createElement('button');b.className='diag '+d.severity;b.innerHTML=svg(d.severity==='change'?'check':d.severity==='error'?'alert':'info')+`<span class="location">${esc(d.file)}:${d.line}</span><span class="message">${esc(d.message)}</span>`;b.title=d.rule;b.addEventListener('click',()=>jump(d));$('diagnostics').append(b)}offset+=250;if(offset<r.diagnostics.length){const more=document.createElement('button');more.id='diag-more';more.className='diag';more.textContent=`Show more (${r.diagnostics.length-offset} remaining)`;more.addEventListener('click',addDiagnostics);$('diagnostics').append(more)}};addDiagnostics();$('validation-details').hidden=!v.output;$('validation-log').textContent=v.output||'';if(v.status==='failed'||v.status==='unavailable'||v.status==='timeout')$('validation-details').open=true;buttons()}
function jump(d){const i=files.findIndex(f=>f.name===d.file);if(i<0)return;selectFile(i);const lines=source.value.split('\n');const start=lines.slice(0,Math.max(0,d.line-1)).reduce((n,l)=>n+l.length+1,0);const pos=Math.min(source.value.length,start+Math.max(0,d.column-1));source.focus();source.setSelectionRange(pos,Math.min(source.value.length,pos+1));source.scrollTop=Math.max(0,(d.line-5)*22);sync('src')}
$('convert').addEventListener('click',()=>convert(false));$('validate').addEventListener('click',()=>convert(true));$('live').addEventListener('change',()=>{clearTimeout(timer);if($('live').checked){if(largeProject()){$('live').checked=false;toast('Large projects use manual conversion');return}convert(false)}});$('output-files').addEventListener('change',showOutput);
async function copyText(s){try{await navigator.clipboard.writeText(s)}catch{const t=document.createElement('textarea');t.value=s;document.body.append(t);t.select();const ok=document.execCommand('copy');t.remove();if(!ok)throw Error('Clipboard unavailable')}toast('Copied to clipboard')}
for(const id of ['copy','copy-icon'])$(id).addEventListener('click',()=>copyText(output.value).catch(e=>toast(e.message)));$('copy-cli').addEventListener('click',()=>copyText($('cli-command').textContent).catch(e=>toast(e.message)));
$('download').addEventListener('click',async()=>{if(!result)return;try{const report={...result,files:result.files.map(f=>({name:f.name}))};const res=await fetch('/api/export',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({files:[...result.files,{name:'go2gno-report.json',content:JSON.stringify(report,null,2)}]})});if(!res.ok)throw Error((await res.json()).error||'Export failed');const url=URL.createObjectURL(await res.blob());const a=document.createElement('a');a.href=url;a.download='go2gno-project.zip';a.click();setTimeout(()=>URL.revokeObjectURL(url),2000);toast('Project ZIP downloaded')}catch(e){toast(e.message)}});
const modal=$('modal');function dialog(title,html){$('modal-title').textContent=title;$('modal-body').innerHTML=html;modal.showModal()};$('close-modal').addEventListener('click',()=>modal.close());modal.addEventListener('click',e=>{if(e.target===modal)modal.close()});
$('examples').addEventListener('click',()=>{dialog('Choose an example',examples.map((x,i)=>`<button class="example-item" data-example="${i}">${svg('code')}<span>${esc(x.name)}<small>${esc(x.desc)}</small></span></button>`).join(''));$('modal-body').querySelectorAll('[data-example]').forEach(b=>b.addEventListener('click',()=>{setFiles(structuredClone(examples[Number(b.dataset.example)].files));modal.close()}))});$('reset').addEventListener('click',()=>{if(confirm('Replace the current project with the default example?'))setFiles(structuredClone(examples[0].files))});
$('settings').addEventListener('click',()=>{dialog('Project settings',`<form id="settings-form"><p>Choose the target architecture. Auto detects direct package-owned state writes in single-package projects. Realm drafts require review of state ownership and crossing APIs.</p><label for="architecture">Target architecture</label><select id="architecture"><option value="auto" ${architecture==='auto'?'selected':''}>Automatic detection</option><option value="pure" ${architecture==='pure'?'selected':''}>Pure package (/p/)</option><option value="realm" ${architecture==='realm'?'selected':''}>Stateful realm (/r/)</option></select><label for="module-path">Gno module path</label><input id="module-path" placeholder="Auto from Go module" value="${esc(modulePath)}"><p>Leave empty to derive a path from go.mod. Current output: ${esc(result?.module||'automatic')}</p><label for="build-tags">Optional portable build tags</label><input id="build-tags" placeholder="appengine, safe, noasm" value="${esc(buildTags.join(', '))}"><p>Use a tag only if the upstream project documents a compatible alternative. Purego is always enabled.</p><label><input id="skip-tests" type="checkbox" ${skipTests?'checked':''}> Migrate production code only (preserve original tests)</label><label for="exclude-tests">Exclude specific tests (relative paths, one per line)</label><textarea id="exclude-tests" rows="3" placeholder="concurrency_test.go">${esc(excludeTests.join('\n'))}</textarea><p>Use your own namespace before deploying on-chain. No wallet or private keys are required for conversion.</p><div class="modal-actions"><button class="primary" type="submit">${svg('check')} Apply settings</button></div></form>`);$('settings-form').addEventListener('submit',e=>{e.preventDefault();const p=$('module-path').value.trim();if(p&&(!/^gno\.land\/[pr]\/[a-z][a-z0-9_]*(\/[a-z][a-z0-9_]*)+$/.test(p)||p.length>160)){toast('Enter a valid Gno package path');return}const excluded=[...new Set($('exclude-tests').value.split(/[\n,]/).map(s=>s.trim()).filter(Boolean))];if(excluded.some(n=>!n.endsWith('_test.go')||!files.some(f=>f.name===n))){toast('Choose existing relative _test.go files');return}const tags=[...new Set($('build-tags').value.split(/[\s,]+/).filter(Boolean))];if(tags.some(t=>!['purego','appengine','safe','noasm'].includes(t))){toast('Unsupported build tag');return}modulePath=p;architecture=$('architecture').value;buildTags=tags;skipTests=$('skip-tests').checked;excludeTests=excluded;modal.close();invalidate(true)})});
$('github').addEventListener('click',()=>{dialog('Import public GitHub repository',`<form id="github-form"><p>Import Go source files from the default branch of a public GitHub repository. External dependencies are flagged for review.</p><label for="repo-url">Repository URL</label><input id="repo-url" placeholder="https://github.com/owner/repository" required><div class="modal-actions"><button class="primary" id="github-submit" type="submit">${svg('github')} Import repository</button></div></form>`);$('github-form').addEventListener('submit',async e=>{e.preventDefault();const b=$('github-submit');b.disabled=true;b.textContent='Importing…';try{const r=await api('/api/import/github',{url:$('repo-url').value});setFiles(r.files);modal.close();toast('Repository imported')}catch(e){toast(e.message)}finally{b.disabled=false;b.innerHTML=svg('github')+' Import repository'}})});
$('upload').addEventListener('click',()=>$('file-input').click());$('folder').addEventListener('click',()=>$('folder-input').click());
async function readFiles(list,folder=false){if(!list.length)return;try{if(list.length===1&&list[0].name.endsWith('.zip')){if(list[0].size>limits.archive)throw Error('ZIP exceeds 32 MiB');const res=await fetch('/api/import/zip',{method:'POST',body:list[0]});const r=await res.json();if(!res.ok)throw Error(r.error);setFiles(r.files);return}let total=0,fs=[];for(const f of list){let name=folder?f.webkitRelativePath.split('/').slice(1).join('/'):f.name;if(!supportedFile(name))continue;if(name.split('/').some(x=>x.startsWith('.')||['vendor','testdata','node_modules'].includes(x)))continue;total+=f.size;if(total>limits.source||fs.length>=limits.files)throw Error('Project exceeds 500 files or 10 MiB');fs.push({name,content:await f.text()})}setFiles(fs);toast(`${fs.length} source files imported`)}catch(e){toast(e.message)}}
$('file-input').addEventListener('change',e=>{readFiles([...e.target.files]);e.target.value=''});$('folder-input').addEventListener('change',e=>{readFiles([...e.target.files],true);e.target.value=''});
$('add-file').addEventListener('click',()=>{dialog('Add Go file',`<form id="add-form"><label for="new-file">Relative file name</label><input id="new-file" value="utils.go" required><div class="modal-actions"><button class="primary" type="submit">${svg('plus')} Add file</button></div></form>`);$('add-form').addEventListener('submit',e=>{e.preventDefault();let n=$('new-file').value.trim();if(!/^[a-zA-Z0-9_\-/]+\.go$/.test(n)||n.startsWith('/')||n.includes('//')||files.some(f=>f.name===n)||files.length>=limits.files){toast('Choose a unique relative Go file name');return}const pkg=source.value.match(/^\s*package\s+(\w+)/m)?.[1]||'utils';files.push({name:n,content:`package ${pkg}\n\n`});selectFile(files.length-1);modal.close();invalidate(true)})});
async function health(){try{const r=await fetch('/api/health');const d=await r.json();validatorReady=d.validator;$('validator-state').innerHTML=`<span class="signal${validatorReady?'':' amber'}"></span><span>${validatorReady?'Validator runner detected':'Gno validator not installed'}</span>`}catch{$('validator-state').innerHTML='<span class="signal amber"></span><span>Backend unavailable</span>'}}
selectFile(0);buttons();health();convert(false);
