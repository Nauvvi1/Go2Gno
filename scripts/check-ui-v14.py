"""Static UI contract checks; not a browser E2E test."""
from pathlib import Path
import re, subprocess
root=Path(__file__).resolve().parents[1]
html=(root/'internal/webapp/static/index.html').read_text();js=(root/'internal/webapp/static/app.js').read_text()
removed=['OPEN SOURCE MIGRATION TOOL','DEVELOPER TOOLS','DETERMINISTIC BY DESIGN','Your source is not stored. No AI API required.','Built for Gnome Tavern Hackathon 2026']
assert all(x.casefold() not in html.casefold() for x in removed)
nav=re.search(r'<nav\b.*?</nav>',html,re.S).group();assert len(re.findall(r'<a\b',nav))==1 and 'https://github.com/Nauvvi1/Go2Gno' in nav
assert not re.search(r'<[^>]+(?:id|class)="[^"]*version(?:-badge)?[^"]*"',html,re.I)
assert set(re.findall(r'<use href="#([^"]+)"',html))<=set(re.findall(r'<symbol id="([^"]+)"',html))
for phrase in ['AI Migration Agents','Behavioral Verification','Learning from Migration Failures','Automated Go Library Migration']:
    assert phrase in html
code='\n'.join(re.findall(r'^const routine(?:Rules|Diagnostic)=.*$',js,re.M));assert len(code)>0
code+='''\nconst assert=require('node:assert/strict');
for(const rule of ['MAIN_PACKAGE','EXECUTABLE_SCOPE','PRINT_VM_OUTPUT','TESTING_REVIEW']) assert(routineDiagnostic({severity:'warning',rule,message:''}));
for(const rule of ['FMT_DYNAMIC_WIDTH_COST','CROSS_PACKAGE_STATE','JSON_ERROR_ABI','IMPORT_REVIEW']) assert(!routineDiagnostic({severity:'warning',rule,message:''}));
assert(!routineDiagnostic({severity:'error',rule:'MAIN_PACKAGE',message:''}));
'''
subprocess.run(['node','--check',str(root/'internal/webapp/static/app.js')],check=True)
subprocess.run(['node','-e',code],check=True)
print('UI static contract and diagnostic classification: PASS')
