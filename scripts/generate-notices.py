"""Build notices/SBOM from the pinned, locally restored inputs. No downloads."""
import argparse, base64, hashlib, json, pathlib, xml.etree.ElementTree as ET

ROOT=pathlib.Path(__file__).resolve().parents[1]
MODULES=[
 ('github.com/Microsoft/go-winio','v0.6.4','MIT'),
 ('github.com/fclairamb/ftpserverlib','v0.33.1','MIT'),
 ('github.com/pkg/sftp','v1.13.12','BSD-2-Clause'),
 ('github.com/spf13/afero','v1.15.0','Apache-2.0'),
 ('github.com/kr/fs','v0.1.0','BSD-2-Clause'),
 ('golang.org/x/crypto','v0.59.0','BSD-3-Clause'),
 ('golang.org/x/sys','v0.50.0','BSD-3-Clause'),
 ('golang.org/x/text','v0.44.0','BSD-3-Clause')]

def main():
 p=argparse.ArgumentParser()
 for arg in ['module-cache','nuget-cache','go-root','nsis-copyright']:p.add_argument('--'+arg,type=pathlib.Path,required=True)
 a=p.parse_args();folder=ROOT/'licenses';folder.mkdir(exist_ok=True)
 notices=['JetFXP-Server 1.0.0 — third-party notices\n\nOwn code: MIT, Michael Lappenbusch, www.perplex.click.\nThe server includes modified Artwork.cs from the supplied JetFXP source under the owner-specified MIT license.\nGo and .NET runtime code is distributed under the notices below.\nThe two local server-library forks retain their original licenses; see docs/upstream-patches.\nNSIS compiler is a build tool; the generated zlib/amd64 Unicode stub and bundled nsExec plugin are covered by the NSIS notice. No GPL compiler binary is shipped.\nTest-only FluentFTP/SSH.NET dependencies and the client application are not in product binaries.\n']
 components=[]
 def add_notice(label,path):
  content=path.read_text(encoding='utf-8-sig');safe=''.join(c if c.isalnum() or c in '.-_' else '_' for c in label)
  (folder/(safe+'.txt')).write_text(content,encoding='utf-8');notices.append('\n'+'='*78+'\n'+label+'\n'+'='*78+'\n'+content+'\n')
 def component(name,version,license_id,kind='library',scope='required',purl=None):
  item={'type':kind,'bom-ref':name+'@'+version,'name':name,'version':version,'scope':scope,'licenses':[{'license':{'id':license_id}}]}
  if purl:item['purl']=purl
  components.append(item);return item
 for name,version,lic in MODULES:
  if name.endswith('/ftpserverlib'):d=ROOT/'engine/third_party/ftpserverlib'
  elif name=='github.com/pkg/sftp':d=ROOT/'engine/third_party/sftp'
  else:d=a.module_cache/(''.join('!'+c.lower() if c.isupper() else c for c in name)+'@'+version)
  license_files=[x for x in d.iterdir() if x.is_file() and x.name.lower().startswith(('license','notice','patents'))]
  if not license_files:raise RuntimeError('Missing license '+name)
  for file in sorted(license_files):add_notice(name+' '+version+' '+file.name,file)
  item=component(name,version,lic,purl='pkg:golang/'+name+'@'+version)
  if name.endswith('/ftpserverlib') or name=='github.com/pkg/sftp':
   patch=ROOT/'docs/upstream-patches'/(name.split('/')[-1]+'.patch')
   item['modified']=True;item['properties']=[{'name':'jetfxp:localPatchSHA256','value':hashlib.sha256(patch.read_bytes()).hexdigest()}]
 add_notice('Go 1.27.4 runtime LICENSE',a.go_root/'LICENSE');add_notice('Go runtime PATENTS',a.go_root/'PATENTS')
 component('Go runtime','1.27.4','BSD-3-Clause',kind='framework')
 for name in ['microsoft.netcore.app.runtime.win-x64','microsoft.windowsdesktop.app.runtime.win-x64']:
  d=a.nuget_cache/name/'10.0.15';found=False
  for file in sorted(d.iterdir()):
   if file.is_file() and ('license' in file.name.lower() or 'notices' in file.name.lower()):add_notice(name+' 10.0.15 '+file.name,file);found=True
  if not found:raise RuntimeError('Missing runtime notices '+name)
  component(name,'10.0.15','MIT',kind='framework',purl='pkg:nuget/'+name+'@10.0.15')
 add_notice('NSIS 3.13 copyright and license scopes',a.nsis_copyright)
 component('NSIS generated installer stub and nsExec','3.13','Zlib')
 component('NSIS compiler (not distributed)','3.13','GPL-2.0-or-later',kind='application',scope='excluded')
 component('.NET SDK (build only)','10.0.404','MIT',kind='application',scope='excluded')
 # Lockfiles describe test-only and optional external-client harness inputs.
 seen=set()
 for lock in (ROOT/'tests').glob('*/packages.lock.json'):
  for framework,deps in json.loads(lock.read_text())['dependencies'].items():
   for name,spec in deps.items():
    version=spec.get('resolved')
    if not version or (name.lower(),version) in seen:continue
    seen.add((name.lower(),version));d=a.nuget_cache/name.lower()/version
    license_id='MIT'
    if name.lower().startswith('xunit'):license_id='Apache-2.0'
    nuspec=next(d.glob('*.nuspec'),None)
    if nuspec:
     tree=ET.parse(nuspec)
     for element in tree.iter():
      if element.tag.split('}')[-1]=='license' and element.attrib.get('type')=='expression':license_id=element.text or license_id
    item=component(name,version,license_id,scope='excluded',purl='pkg:nuget/'+name+'@'+version)
    if spec.get('contentHash'):item['hashes']=[{'alg':'SHA-512','content':base64.b64decode(spec['contentHash']).hex()}]
    item['properties']=[{'name':'jetfxp:scope','value':'test/optional original-client adapter harness; not shipped in Windows app'}]
 (ROOT/'THIRD_PARTY_NOTICES.txt').write_text(''.join(notices),encoding='utf-8')
 sbom={'bomFormat':'CycloneDX','specVersion':'1.6','version':1,'metadata':{'component':{'type':'application','name':'JetFXP-Server','version':'1.0.0','licenses':[{'license':{'id':'MIT'}}]},'properties':[{'name':'jetfxp:releasePolicy','value':'1.0.0 requested with native Windows operation accepted as an assumption'},{'name':'jetfxp:nativeWindowsAcceptance','value':'not executed; see RELEASE_TEST_REPORT.md'},{'name':'jetfxp:dotnetRuntimeSubcomponents','value':'Full upstream THIRD-PARTY-NOTICES.TXT reproduced in THIRD_PARTY_NOTICES.txt'}]},'components':components}
 (ROOT/'SBOM.cdx.json').write_text(json.dumps(sbom,indent=2)+'\n')
 print(f'Wrote notices and {len(components)} SBOM components.')

if __name__=='__main__':main()
