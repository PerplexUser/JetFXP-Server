"""Package validated Windows binaries and the exact server source inventory."""
import argparse, hashlib, json, pathlib, shutil, subprocess, zipfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
VERSION = "1.0.0"

def digest(path):
    with path.open('rb') as source:
        return hashlib.file_digest(source, 'sha256').hexdigest()

def manifest(folder):
    names = sorted(p.name for p in folder.iterdir() if p.is_file() and p.name not in {'SHA256SUMS.txt', 'package-manifest.json'})
    (folder/'SHA256SUMS.txt').write_text(''.join(f'{digest(folder/name)}  {name}\n' for name in names), encoding='utf-8')
    (folder/'package-manifest.json').write_text(json.dumps({'version': VERSION, 'files': names+['SHA256SUMS.txt']}, indent=2), encoding='utf-8')

def main():
    args = argparse.ArgumentParser(); args.add_argument('--nsis', required=True); options = args.parse_args()
    out = ROOT/'artifacts'; portable = out/'portable'; installed = out/'installed'; release = out/'release'
    release.mkdir(exist_ok=True)
    for p in portable.glob('*.pdb'): p.unlink()
    shutil.copy2(out/'JetFXP-Server.Engine.exe', portable)
    for name in ['README.md','LICENSE','THIRD_PARTY_NOTICES.txt','SECURITY.md','SBOM.cdx.json']:
        shutil.copy2(ROOT/name, portable/name)
    for name in ['RELEASE_TEST_REPORT.md','GETTING_STARTED.md','BACKUP_RESTORE.md','TROUBLESHOOTING.md','KNOWN_LIMITATIONS.md']:
        shutil.copy2(ROOT/'docs'/name, portable/name)
    shutil.copy2(ROOT/'scripts/configure-firewall.ps1', portable)
    (portable/'JetFXP-Server.portable').write_text('',encoding='ascii')
    # Do not bundle Data, development binaries, test accounts, PDBs or client code.
    for p in portable.iterdir():
        if not p.is_file(): raise RuntimeError(f'Unexpected directory in publish payload: {p.name}')
    manifest(portable)
    if installed.exists(): shutil.rmtree(installed)
    shutil.copytree(portable,installed)
    (installed/'JetFXP-Server.portable').unlink(); manifest(installed)
    (ROOT/'installer/uninstall-files.nsh').write_text(''.join(f' Delete "$INSTDIR\\{p.name}"\n' for p in sorted(installed.iterdir()) if p.name!='package-manifest.json'),encoding='utf-8')
    setup = release/f'JetFXP-Server-v{VERSION}-win-x64-setup.exe'
    subprocess.run([options.nsis,f'-DPAYLOAD={installed}',f'-DOUTPUT={setup}',str(ROOT/'installer/JetFXP-Server.nsi')],check=True,cwd=ROOT/'installer')
    with zipfile.ZipFile(release/f'JetFXP-Server-v{VERSION}-win-x64-portable.zip','w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
        for p in sorted(portable.iterdir()): z.write(p, 'JetFXP-Server/'+p.name)
        z.writestr('JetFXP-Server/Data/', b'')
    # Explicit source inventory permits building an extracted archive without Git.
    files=(ROOT/'source-files.txt').read_text(encoding='utf-8').splitlines()
    with zipfile.ZipFile(release/f'JetFXP-Server-v{VERSION}-source.zip','w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
        for name in filter(None,files):
            p=ROOT/name
            if not p.is_file(): raise RuntimeError('Missing source file: '+name)
            z.write(p,'JetFXP-Server/'+name)
    for name in ['SBOM.cdx.json']: shutil.copy2(ROOT/name,release/name)
    (release/'SHA256SUMS.txt').write_text(''.join(f'{digest(p)}  {p.name}\n' for p in sorted(release.iterdir()) if p.is_file() and p.name!='SHA256SUMS.txt'),encoding='utf-8')
    print(json.dumps([{'file':p.name,'bytes':p.stat().st_size} for p in sorted(release.iterdir())],indent=2))

if __name__=='__main__': main()
