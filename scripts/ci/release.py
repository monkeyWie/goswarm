#!/usr/bin/env python3
"""Version metadata and an explicit, checked list of public release assets."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import ssl
import subprocess

ROOT = Path(__file__).resolve().parents[2]
STABLE = r'(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'
SEMVER = STABLE + r'(?:-[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?'
DESKTOP = ('macos_arm64', 'macos_x64', 'windows_x64', 'windows_arm64', 'linux_x64', 'linux_arm64')


def desktop_suffixes(target):
    if target.startswith('macos_'):
        return ('.dmg',)
    if target.startswith('windows_'):
        return ('-setup.exe',)
    if target.startswith('linux_'):
        return ('.deb', '.pkg.tar.gz', '.AppImage')
    raise SystemExit(f'Unsupported desktop target: {target}')


def desktop_assets(v):
    return [f'goswarm-{v}-{t.replace("_", "-")}{suffix}'
            for t in DESKTOP for suffix in desktop_suffixes(t)]


def server_assets(v):
    return [f'goswarm-server-{v}-{o}-{a}' + ('.zip' if o == 'windows' else '.tar.gz')
                for o in ('linux', 'darwin', 'windows') for a in ('amd64', 'arm64')]


def package_names(v, debug=False):
    android = f'goswarm-{v}-android-arm64' + ('-debug.apk' if debug else '.apk')
    return desktop_assets(v) + [f'goswarm-{v}-ios-unsigned.ipa', android] + server_assets(v)


def digest(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda: f.read(1024 * 1024), b''):
            h.update(block)
    return h.hexdigest()


def checksum(path):
    path.with_name(path.name + '.sha256').write_text(f'{digest(path)}  {path.name}\n')


def version(value):
    if not re.fullmatch(SEMVER, value):
        raise SystemExit(f'Invalid version: {value!r}; expected X.Y.Z or X.Y.Z-prerelease')
    return value


def github(path):
    return json.loads(subprocess.check_output(['gh', 'api', 'repos/{owner}/{repo}/' + path], timeout=30))


def release_version(requested, base, *, preview=False):
    if os.environ.get('GITHUB_REF') != 'refs/heads/main':
        raise SystemExit('Prepare releases from main')
    requested = requested.strip()
    v = version(requested.removeprefix('v')) if requested else None
    # Keep only the release flags and tags across all pages, even for large asset lists.
    rows = subprocess.check_output([
        'gh', 'api', '--paginate', 'repos/{owner}/{repo}/releases?per_page=100',
        '--jq', '.[] | {tag_name,draft,prerelease}',
    ], text=True, timeout=90)
    releases = [json.loads(line) for line in rows.splitlines()]
    if not v:
        stable = []
        for item in releases:
            match = re.fullmatch('v' + STABLE, item['tag_name'])
            if match and not item['draft'] and not item['prerelease']:
                stable.append(tuple(map(int, match.groups())))
        if stable:
            major, minor, patch = max(stable)
            v = f'{major}.{minor}.{patch + 1}'
        else:
            v = version(base)
    if preview:
        return v
    tag = 'v' + v
    if any(item['tag_name'] == tag for item in releases):
        raise SystemExit(f'{tag} already has a release or draft. Review it before preparing another build.')
    refs = github('git/matching-refs/tags/' + tag)
    if any(item['ref'] == 'refs/tags/' + tag for item in refs):
        raise SystemExit(f'Tag {tag} already exists on GitHub')
    return v


def output(**values):
    lines = ''.join(f'{name}={value}\n' for name, value in values.items())
    if os.environ.get('GITHUB_OUTPUT'):
        with open(os.environ['GITHUB_OUTPUT'], 'a') as f:
            f.write(lines)
    print(lines, end='')


def build_key(v):
    # The certificate is public. Never export the PEM or hash the private key.
    encoded = os.getenv('ANDROID_SIGNING_PEM_BASE64')
    if not encoded:
        return ''
    pem = base64.b64decode(encoded, validate=True).decode()
    cert = re.search(r'-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----', pem, re.S)
    if not cert:
        raise SystemExit('Missing Android signing certificate')
    fingerprint = hashlib.sha256(ssl.PEM_cert_to_DER_cert(cert.group())).hexdigest()
    settings = [v, fingerprint, os.getenv('GOSWARM_UPDATE_PUBLIC_KEY', ''),
                os.getenv('GOSWARM_SERVER_URL', ''), os.getenv('GOSWARM_GOOGLE_LOGIN', ''),
                os.getenv('GOSWARM_GITHUB_LOGIN', '')]
    return hashlib.sha256(json.dumps(settings).encode()).hexdigest()


def previous_build(key):
    sha = os.environ['GITHUB_SHA']
    path = f'actions/workflows/ci.yml/runs?branch=main&event=push&status=success&head_sha={sha}&per_page=10'
    for run in github(path)['workflow_runs']:
        if (run['path'] != '.github/workflows/ci.yml' or run['event'] != 'push'
                or run['head_branch'] != 'main' or run['head_sha'] != sha
                or run['status'] != 'completed' or run['conclusion'] != 'success'
                or (run.get('head_repository') or {}).get('full_name') != os.environ['GITHUB_REPOSITORY']):
            continue
        run_id = int(run['id'])
        artifacts = github(f'actions/runs/{run_id}/artifacts?per_page=100')['artifacts']
        available = {a['name'] for a in artifacts if not a['expired'] and a['size_in_bytes'] > 0
                     and a.get('digest') and a['workflow_run']['id'] == run_id}
        if {'release-bundle', 'docker-linux-' + key} <= available:
            return run_id, int(run['run_number'])
    return None


def metadata(args):
    config = (ROOT / 'clients/nsgo/nsgo.yaml').read_text(encoding='utf-8')
    base = re.search(r'^version:\s*([0-9.]+)\s*$', config, re.M).group(1)
    run = int(os.environ.get('GITHUB_RUN_NUMBER', '1'))
    event = os.getenv('GITHUB_EVENT_NAME')
    key = ''
    source = ''
    if event == 'workflow_dispatch':
        v = release_version(os.environ.get('RELEASE_VERSION', ''), base)
        if os.getenv('IGNORE_CACHE') != 'true':
            key = build_key(v)
            if key:
                try:
                    cached = previous_build(key)
                except (subprocess.SubprocessError, json.JSONDecodeError):
                    print('::warning::Could not query CI artifacts. Running a full build.')
                    cached = None
                if cached:
                    source, run = cached
        message = (f'Reusing verified main build #{run} (run {source}) for v{v}.' if source else
                   f'Running all tests and builds for v{v}.')
        if os.getenv('GITHUB_STEP_SUMMARY'):
            with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as summary:
                print(message, file=summary)
    elif event == 'push' and os.getenv('GITHUB_REF') == 'refs/heads/main':
        v = release_version('', base, preview=True)
        key = build_key(v)
    else:
        v = version(f'{base}-dev.{run}')
    output(version=v, build_number=run, build_key=key, reuse_run=source)


def draft(args):
    if os.environ['GITHUB_EVENT_NAME'] != 'workflow_dispatch':
        raise SystemExit('Only manual runs can prepare a release')
    # Recheck conflicts after the build without recalculating the version.
    v = release_version(args.version, None)
    tag = 'v' + v
    sha = os.environ['GITHUB_SHA']
    names = package_names(v)
    if (args.output / 'nsgo-update.yaml').is_file():
        names.append('nsgo-update.yaml')
    digests = {name: 'sha256:' + digest(args.output / name) for name in names}
    command = ['gh', 'release', 'create', tag, '--draft', '--target', sha,
               '--title', 'Goswarm ' + v, '--notes-file', str(args.notes)]
    if '-' in v:
        command.append('--prerelease')
    subprocess.run([*command, *(str(args.output / name) for name in names)], check=True, timeout=480)
    release_id = int(subprocess.check_output([
        'gh', 'release', 'view', tag, '--json', 'databaseId', '--jq', '.databaseId',
    ], timeout=30))
    data = github(f'releases/{release_id}')
    uploaded = {item['name']: item['digest'] for item in data['assets'] if item['state'] == 'uploaded'}
    if (not data['draft'] or data['tag_name'] != tag or data['target_commitish'] != sha
            or data['prerelease'] != ('-' in v) or uploaded != digests):
        raise SystemExit(f'Inspect the incomplete or mismatched draft for {tag} before continuing')
    output(release_id=release_id)
    with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as summary:
        summary.write(f"Review [{tag}]({data['html_url']}) at `{sha}` with {len(names)} verified assets. "
                      "Select **Publish release** on GitHub when ready.\n")


def docker_source(args):
    event = json.loads(Path(os.environ['GITHUB_EVENT_PATH']).read_text())
    data = event['release']
    tag = data['tag_name']
    v = version(tag.removeprefix('v'))
    if (event['action'] != 'published' or data['draft'] or tag != 'v' + v
            or os.environ['GITHUB_REF'] != 'refs/tags/' + tag):
        raise SystemExit('Expected a published version tag')
    # The release ID survives edits to the draft notes and distinguishes rebuilds.
    name = f"release-{int(data['id'])}"
    artifacts = github('actions/artifacts?name=' + name)['artifacts']
    ids = [a['workflow_run']['id'] for a in artifacts if a['name'] == name and not a['expired']]
    if len(ids) != 1:
        raise SystemExit(f'Expected one unexpired build for {name}')
    run = github(f'actions/runs/{ids[0]}')
    if (run['event'] != 'workflow_dispatch' or run['path'] != '.github/workflows/ci.yml'
            or run['conclusion'] != 'success' or run['head_branch'] != 'main'
            or run['head_repository']['full_name'] != os.environ['GITHUB_REPOSITORY']
            or run['head_sha'] != os.environ['GITHUB_SHA']):
        raise SystemExit('The release does not match a successful preparation run on main')
    output(run_id=ids[0], version=v)


def collect(args):
    source, output = Path(args.source), Path(args.output)
    output.mkdir(parents=True, exist_ok=True)
    for target in args.targets.split(','):
        stem = f'goswarm-{args.version}-{target.replace("_", "-")}'
        bundle = source / f'Goswarm-{args.version}-{target}'
        if target in DESKTOP:
            for suffix in desktop_suffixes(target):
                src = source / 'releases' / (stem + suffix)
                if not src.is_file():
                    raise SystemExit(f'Missing native installer: {src}; enable NSGo installers and install required packaging tools')
                archive = output / src.name
                shutil.copy2(src, archive)
                checksum(archive)
                print(archive)
            continue
        elif target in ('android_arm64', 'ios'):
            suffix = {'android_arm64': '.apk', 'ios': '.ipa'}[target]
            src = source / 'releases' / (stem + suffix)
            if not src.is_file():
                raise SystemExit(f'Missing release file: {src}')
            if target == 'android_arm64' and not os.environ.get('GOSWARM_ANDROID_STABLE_SIGNING'):
                stem += '-debug'
            if target == 'ios':
                stem += '-unsigned'
            archive = output / (stem + suffix)
            shutil.copy2(src, archive)
        elif target == 'ios_simulator':
            if not (bundle / 'Goswarm.app').is_dir():
                raise SystemExit('Missing iOS simulator application')
            continue  # A compile check, not a distributable device package.
        else:
            raise SystemExit(f'Unsupported target: {target}')
        checksum(archive)
        print(archive)


def verify(args):
    output = Path(args.output)
    android = f'goswarm-{args.version}-android-arm64'
    apks = [output / (android + suffix) for suffix in ('.apk', '-debug.apk')]
    apks = [path for path in apks if path.is_file()]
    if len(apks) != 1:
        raise SystemExit('Expected exactly one Android APK')
    expected = package_names(args.version, debug=apks[0].name.endswith('-debug.apk'))
    actual = {p.name for p in output.iterdir() if p.is_file() and p.suffix != '.sha256' and p.name != 'SHA256SUMS'}
    if actual != set(expected):
        raise SystemExit(f'Release assets differ: missing={set(expected) - actual}, unexpected={actual - set(expected)}')
    for name in sorted(expected):
        path = output / name
        if path.stat().st_size == 0:
            raise SystemExit(f'Empty asset: {name}')
        want = f'{digest(path)}  {name}\n'
        if not path.with_name(name + '.sha256').is_file() or path.with_name(name + '.sha256').read_text() != want:
            raise SystemExit(f'Checksum mismatch: {name}')
    (output / 'SHA256SUMS').write_text(''.join(f'{digest(output / name)}  {name}\n' for name in sorted(expected)))
    print(f'Verified {len(expected)} release assets')


def main():
    p = argparse.ArgumentParser(description=__doc__)
    subs = p.add_subparsers(dest='command', required=True)
    subs.add_parser('metadata')
    d = subs.add_parser('draft')
    d.add_argument('--version', required=True, type=version)
    d.add_argument('--output', required=True, type=Path)
    d.add_argument('--notes', required=True, type=Path)
    subs.add_parser('docker-source')
    c = subs.add_parser('collect')
    c.add_argument('--source', required=True)
    c.add_argument('--targets', required=True)
    c.add_argument('--version', required=True, type=version)
    c.add_argument('--output', required=True)
    v = subs.add_parser('verify')
    v.add_argument('--version', required=True, type=version)
    v.add_argument('--output', required=True)
    args = p.parse_args()
    {'metadata': metadata, 'collect': collect, 'verify': verify,
     'draft': draft, 'docker-source': docker_source}[args.command](args)


if __name__ == '__main__':
    main()
