"""Configure ephemeral release builds and sign the final native packages."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

import release

CLIENT = release.ROOT / 'clients/nsgo'
RELEASES = 'https://github.com/monkeyWie/goswarm/releases'
MANIFEST = 'nsgo-update.yaml'


def public_key():
    key = os.environ['GOSWARM_UPDATE_PUBLIC_KEY']
    if not re.fullmatch(r'[A-Za-z0-9+/]{43}=', key):
        raise SystemExit('Expected the public Ed25519 key from go tool nsgo keygen')
    return key


def configure():
    # Only run in the disposable Actions checkout. Local and PR builds stay offline.
    config = CLIENT / 'nsgo.yaml'
    if re.search(r'^updates:', config.read_text(encoding='utf-8'), re.M):
        raise SystemExit('Update configuration already present')
    settings = f"""
updates:
  key: "{public_key()}"
  feed: {RELEASES}/latest/download/
  legacy_appcasts: false
  automatic: false
  automatic_downloads: false
"""
    with config.open('a', encoding='utf-8', newline='\n') as f:
        f.write(settings)


def with_notes(manifest, markdown):
    # The CLI's -release-notes flag moves text over 4 KiB into a separate
    # asset. Use the inline field in a fresh base for 'sign updates' instead.
    body, separator, _ = manifest.partition('\nsignatures:\n')
    if not separator:
        raise SystemExit('Expected a signed NSGo package manifest')
    return body + '\nnotes: ' + json.dumps(markdown, ensure_ascii=False) + '\n'


def native_changelog(markdown):
    # GitHub appends a comparison link after the actual release notes.
    return re.sub(r'(?m)^\*\*Full Changelog\*\*: https://github\.com/monkeyWie/goswarm/compare/\S+\s*\Z',
                  '', markdown).rstrip()


def sign(version, build, output, notes):
    key = public_key()
    if not os.environ.get('NSGO_UPDATES_KEY'):
        raise SystemExit('Configure NSGO_UPDATES_KEY to sign releases')
    output = output.resolve()
    packages = []
    for target in release.DESKTOP:
        for suffix in release.desktop_suffixes(target):
            name = f'goswarm-{version}-{target.replace("_", "-")}{suffix}'
            packages.append(f'{target}={output / name}')
    packages.append(f'android_arm64={output / f"goswarm-{version}-android-arm64.apk"}')
    # NSGo resolves relative references against the feed URL. Pin packages to
    # their release so a newer "latest" cannot change a pending download.
    final = output / MANIFEST
    with tempfile.TemporaryDirectory(dir=output) as tmp:
        feed = Path(tmp) / MANIFEST
        raw = output / 'package-manifest.yaml'
        if final.exists() or raw.exists():
            raise SystemExit('Expected a clean verified release bundle')
        try:
            tool = ['go', 'tool', 'nsgo', 'sign']
            subprocess.run([*tool, 'updates', '-o', str(raw), '-name', 'Goswarm', '-app', 'ai.goswarm.app',
                            '-version', version, '-build-number', build,
                            '-page', f'https://goswarm.ai/download?release=v{version}', *packages], cwd=CLIENT, check=True)
            markdown = native_changelog(notes.read_text(encoding='utf-8'))
            if markdown:
                raw.write_text(with_notes(raw.read_text(encoding='utf-8'), markdown), encoding='utf-8')
                subprocess.run([*tool, 'updates', '-o', str(raw)], cwd=CLIENT, check=True)
            subprocess.run([*tool, 'feed', '-o', str(feed),
                            f'{raw}={RELEASES}/download/v{version}/{MANIFEST}'], cwd=CLIENT, check=True)
            key_id = hashlib.sha256(base64.b64decode(key)).hexdigest()[:16]
            signatures = feed.read_text(encoding='utf-8').partition('\nsignatures:\n')[2]
            if not re.search(rf'^    key: "?{key_id}"?$', signatures, re.M):
                raise SystemExit('Signing key does not match GOSWARM_UPDATE_PUBLIC_KEY')
            feed.rename(final)
        finally:
            raw.unlink(missing_ok=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    commands.add_parser('configure')
    signing = commands.add_parser('sign')
    signing.add_argument('--version', required=True, type=release.version)
    signing.add_argument('--build', required=True)
    signing.add_argument('--notes', required=True, type=Path)
    signing.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    if args.command == 'configure':
        configure()
    else:
        sign(args.version, args.build, args.output, args.notes)
