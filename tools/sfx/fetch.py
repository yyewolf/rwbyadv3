"""Download every source in sources.json into $SFX_CACHE/src and extract the archives.

  python3 -I tools/sfx/fetch.py

Safe to run again: files already there are skipped. Monsters SFX Vol.1 can't be
downloaded (its licence forbids redistribution); this only checks that it's in place.
"""
import json
import os
import shutil
import subprocess
import sys
import urllib.parse
import urllib.request
import zipfile

sys.path.insert(0, os.path.dirname(__file__))
from sampler import src_dir  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))


def download(url, dest):
    if os.path.exists(dest):
        return False
    os.makedirs(os.path.dirname(dest), exist_ok=True)
    tmp = dest + '.part'
    with urllib.request.urlopen(url, timeout=120) as r, open(tmp, 'wb') as f:
        shutil.copyfileobj(r, f)
    os.replace(tmp, dest)
    return True


def extract(archive, into):
    """Unpack a .zip or .7z into into/, refusing any member that would land outside it."""
    os.makedirs(into, exist_ok=True)
    root = os.path.realpath(into)
    if archive.endswith('.zip'):
        with zipfile.ZipFile(archive) as z:
            for m in z.namelist():
                if not os.path.realpath(os.path.join(root, m)).startswith(root + os.sep):
                    raise ValueError(f'{archive}: unsafe member {m}')
            z.extractall(root)
    elif archive.endswith('.7z'):
        listing = subprocess.run(['7z', 'l', '-slt', archive], capture_output=True, text=True, check=True).stdout
        for line in listing.splitlines():
            if line.startswith('Path = ') and line != f'Path = {archive}':
                m = line[7:]
                if not os.path.realpath(os.path.join(root, m)).startswith(root + os.sep):
                    raise ValueError(f'{archive}: unsafe member {m}')
        subprocess.run(['7z', 'x', '-y', f'-o{root}', archive], capture_output=True, check=True)


def main():
    sources = json.load(open(os.path.join(HERE, 'sources.json')))
    src = src_dir()
    for pack in sources['oga']:
        pdir = os.path.join(src, pack['slug'])
        for f in pack['files']:
            path = os.path.join(pdir, f['name'])
            if download(f['url'], path):
                print('got', pack['slug'], f['name'], flush=True)
            if f['name'].endswith(('.zip', '.7z')):
                marker = os.path.join(pdir, '_x', '.' + f['name'] + '.done')
                if not os.path.exists(marker):
                    extract(path, os.path.join(pdir, '_x'))
                    open(marker, 'w').close()
    v = sources['vsco']
    raw = v['repo'].replace('github.com', 'raw.githubusercontent.com') + '/' + v['commit'] + '/'
    got = 0
    for p in v['files']:
        got += download(raw + urllib.parse.quote(p), os.path.join(src, 'vsco', p))
    print(f'vsco: {len(v["files"])} files ({got} new)')
    for m in sources['manual']:
        mdir = os.path.join(src, m['slug'])
        if not os.path.isdir(mdir):
            print(f'MISSING {m["name"]} ({m["license"]}).\n  {m["how"]}\n  Expected at {mdir}')
            sys.exit(1)
    print('all sources in place under', src)


if __name__ == '__main__':
    main()
