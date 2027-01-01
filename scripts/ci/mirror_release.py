"""Mirror only published GitHub release assets, then promote the complete stable feed."""
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

import release
from updates import MANIFEST

LATEST = 'releases/latest/' + MANIFEST
CDN = 'https://dl.goswarm.ai/releases/'
TYPES = {MANIFEST: 'application/yaml', 'catalog.json': 'application/json', 'SHA256SUMS': 'text/plain'}


def github(path):
    return json.loads(subprocess.check_output(
        ['gh', 'api', 'repos/{owner}/{repo}/releases/' + path], timeout=30))


def download(tag, directory):
    version = release.version(tag.removeprefix('v'))
    if tag != 'v' + version:
        raise SystemExit('Expected a v-prefixed release tag')
    data = github('tags/' + tag)
    if data['tag_name'] != tag or data['draft'] or not data['published_at']:
        raise SystemExit('Expected a published release with a matching tag')
    assets = {asset['name']: asset for asset in data['assets']}
    names = release.package_names(version)
    if MANIFEST in assets:
        names.append(MANIFEST)
    # Never download arbitrary extra attachments or use their names as paths.
    if not set(names).issubset(assets):
        raise SystemExit('Incomplete GitHub release')
    patterns = [arg for name in names for arg in ('--pattern', name)]
    subprocess.run(['gh', 'release', 'download', tag, '-D', str(directory), *patterns],
                   timeout=900, check=True)
    for name in names:
        file = directory / name
        asset = assets[name]
        if (asset['state'] != 'uploaded' or file.stat().st_size != asset['size']
                or asset['size'] <= 0 or asset.get('digest') != 'sha256:' + release.digest(file)):
            raise SystemExit(f'GitHub asset verification failed for {name}')
    # The public catalog is the completion marker. Keep it last so an
    # interrupted upload cannot replace working GitHub links on the website.
    catalog = {key: data[key] for key in ('tag_name', 'published_at', 'prerelease', 'draft')}
    catalog['assets'] = [
        dict(name=name, size=assets[name]['size'], digest=assets[name]['digest'],
             browser_download_url=assets[name]['browser_download_url'], mirror_url=f'{CDN}{tag}/{name}')
        for name in names
    ]
    (directory / 'SHA256SUMS').write_text(''.join(
        assets[name]['digest'].removeprefix('sha256:') + '  ' + name + '\n' for name in sorted(names)))
    (directory / 'catalog.json').write_text(json.dumps(catalog, sort_keys=True))
    return names + ['SHA256SUMS', 'catalog.json'], data['prerelease'] or '-' in version


class Bucket:
    def __init__(self):
        account = os.environ['CLOUDFLARE_ACCOUNT_ID']
        if not re.fullmatch('[0-9a-f]{32}', account):
            raise SystemExit('Invalid Cloudflare account ID')
        self.endpoint = f'https://{account}.r2.cloudflarestorage.com'
        self.name = os.environ['GOSWARM_RELEASE_BUCKET']

    def request(self, method, *args):
        return json.loads(subprocess.check_output(
            ['aws', 's3api', method, '--endpoint-url', self.endpoint, '--region', 'auto',
             '--bucket', self.name, '--output', 'json', *args], timeout=240))

    def objects(self, prefix):
        result = self.request('list-objects-v2', '--prefix', prefix)
        return {row['Key']: row['ETag'] for row in result.get('Contents', [])}

    def put(self, key, file, existing):
        # Single PUTs use a content MD5 checked by R2 and returned as the ETag.
        md5 = hashlib.md5(usedforsecurity=False)
        with file.open('rb') as f:
            for chunk in iter(lambda: f.read(1024 * 1024), b''):
                md5.update(chunk)
        etag = f'"{md5.hexdigest()}"'
        if existing == etag:
            return
        if existing and key != LATEST:
            raise SystemExit(f'Refusing to replace different bytes at {key}')
        condition = ['--if-match', existing] if existing else ['--if-none-match', '*']
        cache = ('public, max-age=60, must-revalidate' if key == LATEST
                 else 'public, max-age=31536000, immutable')
        response = self.request('put-object', '--key', key, '--body', str(file),
                                '--content-type', TYPES.get(file.name, 'application/octet-stream'),
                                '--cache-control', cache,
                                '--content-md5', base64.b64encode(md5.digest()).decode(), *condition)
        if response['ETag'] != etag:
            raise SystemExit(f'R2 upload verification failed for {key}')


def mirror(tag, directory, bucket):
    names, prerelease = download(tag, directory)
    prefix = f'releases/{tag}/'
    existing = bucket.objects(prefix)
    for name in names:
        key = prefix + name
        bucket.put(key, directory / name, existing.get(key))
    if not prerelease and MANIFEST in names:
        # Read the previous ETag before checking latest so a concurrent
        # promotion cannot be overwritten by an older job.
        previous = bucket.objects(LATEST).get(LATEST)
        if github('latest')['tag_name'] == tag:
            bucket.put(LATEST, directory / MANIFEST, previous)
    print(f'Mirrored {len(names) - 2} verified assets, checksums and catalog for {tag}')


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as tmp:
        mirror(os.environ['TAG'], Path(tmp), Bucket())
