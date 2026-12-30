#!/usr/bin/env python3
"""Ship the exact Cloudflare Build Output verified by CI, including only console assets."""
import argparse
import json
import shutil
import sys
import tarfile
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts/ci'))
from release import checksum, version

parser = argparse.ArgumentParser()
parser.add_argument('--version', required=True, type=version)
parser.add_argument('--output', default='dist/release', type=Path)
args = parser.parse_args()
out = args.output.resolve()
out.mkdir(parents=True, exist_ok=True)
compiled = ROOT / '.cloudflare/output/v1'
worker = compiled / 'workers/default'
if not (worker / 'bundle/index.js').is_file():
    raise SystemExit('Run pnpm build:worker first')
assets = worker / 'assets'
if ({p.name for p in assets.iterdir()} != {'assets', '_headers'}
        or {p.name for p in (assets / 'assets').iterdir()} != {'chat'}):
    raise SystemExit('Expected console-only assets. Run pnpm build:worker.')
cli = json.loads((ROOT / 'package.json').read_text())['devDependencies']['cf']
with tempfile.TemporaryDirectory(prefix='goswarm-worker-') as tmp:
    bundle = Path(tmp) / f'goswarm-web-worker-{args.version}'
    shutil.copytree(compiled, bundle / '.cloudflare/output/v1')
    shutil.copy2(ROOT / 'packages/worker-core/schema.sql', bundle / 'schema.sql')
    shutil.copy2(ROOT / 'scripts/platform/init-worker-db.mjs', bundle)
    (bundle / 'README.txt').write_text(f"""Install Node.js 24 and the Cloudflare CLI, then run these commands here.
Keep the hidden .cloudflare/output directory with this archive.

npm install -g cf@{cli}
cf auth login
cf deploy --prebuilt
node init-worker-db.mjs schema.sql --remote

Use the workers.dev origin in all clients. The root redirects to /chat/.
This package contains the self-hosted Worker and Web console.
Source and instructions at https://github.com/monkeyWie/goswarm
""")
    archive = out / f'{bundle.name}.tar.gz'
    with tarfile.open(archive, 'w:gz') as tar:
        tar.add(bundle, arcname=bundle.name)
    checksum(archive)
    print(archive)
