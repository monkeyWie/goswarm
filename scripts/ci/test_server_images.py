"""Test Docker Hub tag selection with local fake CLI tools, without a registry."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class ServerImageTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.path = Path(temp.name)
        gh = '''case "$2" in
          */releases/tags/*) cat "$RELEASE_FIXTURE" ;;
          */releases/latest) echo v1.2.3 ;;
          *) exit 1 ;;
        esac'''
        for name, command in [('docker', 'echo "$@"'), ('gh', gh)]:
            tool = self.path / name
            tool.write_text('#!/bin/sh\n' + command + '\n')
            tool.chmod(0o755)

    def plan(self, version, event='release', action='published', corrupt=False, mismatch=False, prerelease=False):
        assets = []
        for arch in ['386', 'amd64', 'arm', 'arm64']:
            path = self.path / f'goswarm-server-{version}-linux-{arch}.tar.gz'
            path.write_bytes(b'test')
            digest = hashlib.sha256(path.read_bytes()).hexdigest()
            assets.append(dict(name=path.name, state='uploaded', digest='sha256:' + ('wrong' if mismatch else digest)))
            path.with_suffix('.gz.sha256').write_text(f'{digest}  {path.name}\n')
            if corrupt and arch == 'arm':
                path.write_bytes(b'changed')
        event_path = self.path / 'event.json'
        data = dict(id=123, tag_name='v' + version, prerelease=prerelease, draft=False)
        event_path.write_text(json.dumps(dict(action=action, release=data)))
        fixture = self.path / 'release.json'
        fixture.write_text(json.dumps(dict(**data, assets=assets)))
        result = subprocess.run(
            ['bash', 'scripts/ci/build-server-images.sh', version, str(self.path), 'publish'],
            cwd=ROOT, capture_output=True, text=True,
            env={**os.environ, 'PATH': str(self.path) + os.pathsep + os.environ['PATH'],
                 'GITHUB_EVENT_NAME': event, 'GITHUB_REPOSITORY': 'monkeyWie/goswarm',
                 'GITHUB_EVENT_PATH': str(event_path), 'RELEASE_FIXTURE': str(fixture),
                 'GITHUB_REF': 'refs/tags/v' + version, 'SSL_CERT_FILE': str(ROOT / 'LICENSE')},
        )
        return result

    def test_only_current_stable_release_promotes_latest(self):
        for version in ['1.2.3', '1.2.4-rc.1', '1.2.2']:
            with self.subTest(version=version):
                result = self.plan(version)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn('--platform linux/amd64,linux/arm64,linux/386,linux/arm/v7', result.stdout)
                self.assertIn(f'--tag liwei2633/goswarm-server:v{version}', result.stdout)
                self.assertEqual(':latest' in result.stdout, version == '1.2.3')
                self.assertEqual(result.stdout.count('--push'), 1)

        result = self.plan('1.2.3', prerelease=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn(':latest', result.stdout)

    def test_only_verified_packages_on_publication_can_publish(self):
        for result in [self.plan('1.2.3', event='pull_request'), self.plan('1.2.3', event='push'),
                       self.plan('1.2.3', action='edited'), self.plan('1.2.3', corrupt=True),
                       self.plan('1.2.3', mismatch=True)]:
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn('--push', result.stdout)
