import hashlib
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock, patch

import mirror_release as mirror
import release
import updates


class MirrorTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.bucket = Mock()
        self.bucket.objects.return_value = {mirror.LATEST: '"previous"'}
        self.tag = 'v1.2.3'
        self.files = ['goswarm-1.2.3-android-arm64.apk', mirror.MANIFEST]
        self.uploads = self.files + ['SHA256SUMS', 'catalog.json']

    def test_only_promote_after_complete_stable_upload(self):
        for prerelease, latest, promote in [(False, self.tag, True), (True, self.tag, False),
                                           (False, 'v1.2.4', False)]:
            with self.subTest(prerelease=prerelease, latest=latest), \
                    patch.object(mirror, 'download', return_value=(self.uploads, prerelease)), \
                    patch.object(mirror, 'github', return_value={'tag_name': latest}):
                self.bucket.reset_mock()
                mirror.mirror(self.tag, self.root, self.bucket)
                expected = [f'releases/{self.tag}/{file}' for file in self.uploads]
                if promote:
                    expected.append(mirror.LATEST)
                    self.assertEqual(self.bucket.put.call_args.args[2], '"previous"')
                self.assertEqual([c.args[0] for c in self.bucket.put.call_args_list], expected)

    def test_partial_upload_does_not_change_stable_feed(self):
        self.bucket.put.side_effect = OSError('interrupted')
        with patch.object(mirror, 'download', return_value=(self.uploads, False)), self.assertRaises(OSError):
            mirror.mirror(self.tag, self.root, self.bucket)
        self.assertEqual(self.bucket.put.call_count, 1)
        self.assertNotEqual(self.bucket.put.call_args.args[0], mirror.LATEST)

    def test_reject_draft_missing_asset_or_bad_digest_before_upload(self):
        names = release.desktop_assets('1.2.3') + release.server_assets('1.2.3') + self.files + [
            'goswarm-1.2.3-ios-unsigned.ipa']
        assets = []
        for name in names:
            (self.root / name).write_bytes(b'package')
            assets.append(dict(name=name, size=7, state='uploaded', browser_download_url='https://github.com/' + name, digest='sha256:' + release.digest(self.root / name)))
        data = dict(tag_name=self.tag, published_at='2026-01-02', draft=False, prerelease=False, assets=assets)
        with patch.object(mirror, 'github', return_value=data), patch.object(mirror.subprocess, 'run'):
            files, _ = mirror.download(self.tag, self.root)
            self.assertEqual(set(files[:-2]), set(names))
            self.assertEqual(files[-2:], ['SHA256SUMS', 'catalog.json'])
            catalog = json.loads((self.root / 'catalog.json').read_text())
            self.assertEqual({a['name'] for a in catalog['assets']}, set(names))
            for item in catalog['assets']:
                name = item['name']
                self.assertEqual(item['mirror_url'], f'https://dl.goswarm.ai/releases/{self.tag}/{name}')
                self.assertEqual(item['digest'], 'sha256:' + release.digest(self.root / name))
            self.assertEqual((self.root / 'SHA256SUMS').read_text().splitlines(),
                             [f'{release.digest(self.root / n)}  {n}' for n in sorted(names)])
            (self.root / names[-1]).write_bytes(b'corrupt')
            with self.assertRaisesRegex(SystemExit, 'verification failed'):
                mirror.mirror(self.tag, self.root, self.bucket)
            assets.pop()
            with self.assertRaisesRegex(SystemExit, 'Incomplete'):
                mirror.mirror(self.tag, self.root, self.bucket)
            data['draft'] = True
            with self.assertRaisesRegex(SystemExit, 'published'):
                mirror.mirror(self.tag, self.root, self.bucket)
        self.bucket.put.assert_not_called()

    def test_reruns_skip_identical_assets_and_use_conditional_writes(self):
        with patch.dict(os.environ, CLOUDFLARE_ACCOUNT_ID='a'*32, GOSWARM_RELEASE_BUCKET='sample'):
            bucket = mirror.Bucket()
        file = self.root / 'package'
        file.write_bytes(b'package')
        etag = '"' + hashlib.md5(b'package', usedforsecurity=False).hexdigest() + '"'
        bucket.request = Mock(return_value={'ETag': etag})
        bucket.put('releases/v1.2.3/a', file, etag)
        with self.assertRaisesRegex(SystemExit, 'Refusing'):
            bucket.put('releases/v1.2.3/a', file, '"other"')
        bucket.request.assert_not_called()
        bucket.put('releases/v1.2.3/a', file, None)
        self.assertEqual(bucket.request.call_args.args[-2:], ('--if-none-match', '*'))
        self.assertIn('public, max-age=31536000, immutable', bucket.request.call_args.args)
        self.assertIn('application/octet-stream', bucket.request.call_args.args)
        feed = self.root / mirror.MANIFEST
        file.rename(feed)
        bucket.put(mirror.LATEST, feed, '"previous"')
        self.assertIn('public, max-age=60, must-revalidate', bucket.request.call_args.args)
        self.assertIn('application/yaml', bucket.request.call_args.args)
        self.assertEqual(bucket.request.call_args.args[-2:], ('--if-match', '"previous"'))

    def test_inline_changelog_keeps_full_markdown_without_github_footer(self):
        body = '## Changes\n\n' + '- **修复** [issue](https://example.org)\n' * 150 + '\nsignatures:\n"end"'
        footer = '\n\n**Full Changelog**: https://github.com/monkeyWie/goswarm/compare/v1.2.2...v1.2.3\n'
        self.assertEqual(updates.native_changelog(body + footer), body)
        self.assertEqual(updates.native_changelog(body), body)
        base = 'format: 1\nsignatures:\n  - key: previous\n'
        self.assertEqual(updates.with_notes(base, body).splitlines(),
                         ['format: 1', 'notes: ' + json.dumps(body, ensure_ascii=False)])
        with self.assertRaises(SystemExit):
            updates.with_notes('format: 1\n', body)

    def test_client_configuration_rejects_invalid_public_key(self):
        config = self.root / 'nsgo.yaml'
        config.write_text('name: Goswarm\n')
        with patch.object(updates, 'CLIENT', self.root), patch.dict(os.environ, GOSWARM_UPDATE_PUBLIC_KEY='broken'):
            with self.assertRaises(SystemExit):
                updates.configure()
            self.assertEqual(config.read_text(), 'name: Goswarm\n')
