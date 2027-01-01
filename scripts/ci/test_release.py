import base64
import contextlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from types import SimpleNamespace
from unittest.mock import patch

import release
import updates


class ReleaseContractTests(unittest.TestCase):
    def test_windows_update_configuration_reads_utf8(self):
        read = Path.read_text

        def windows_read(path, encoding=None):
            return read(path, encoding=encoding or 'cp1252')

        with tempfile.TemporaryDirectory() as tmp:
            config = Path(tmp) / 'nsgo.yaml'
            original = "name: Goswarm\r\n# 反馈\r\n".encode('utf-8')
            config.write_bytes(original)
            with patch.object(updates, 'CLIENT', config.parent), patch.object(Path, 'read_text', windows_read), \
                    patch.dict(os.environ, GOSWARM_UPDATE_PUBLIC_KEY='A' * 43 + '='):
                updates.configure()
                with self.assertRaisesRegex(SystemExit, 'already present'):
                    updates.configure()
            self.assertTrue(config.read_bytes().startswith(original))
            self.assertEqual(config.read_text(encoding='utf-8').count('updates:'), 1)

    def test_metadata(self):
        env = dict(GITHUB_REF='refs/heads/main', GITHUB_RUN_NUMBER='21', GITHUB_OUTPUT='',
                   ANDROID_SIGNING_PEM_BASE64='', GITHUB_STEP_SUMMARY='',
                   RELEASE_VERSION=' v1.2.3-rc.1 ', GITHUB_EVENT_NAME='workflow_dispatch')
        with patch.dict(os.environ, env), patch.object(release.subprocess, 'check_output', side_effect=['', '[]']) as gh:
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                release.metadata(None)
            self.assertEqual('version=1.2.3-rc.1\nbuild_number=21\nbuild_key=\nreuse_run=\n', out.getvalue())
            self.assertIn('--paginate', gh.call_args_list[0].args[0])
            self.assertIn('repos/{owner}/{repo}/git/matching-refs/tags/v1.2.3-rc.1', gh.call_args.args[0])
            gh.side_effect = [json.dumps(dict(tag_name='v1.2.2', draft=False, prerelease=False))]
            with patch.dict(os.environ, GITHUB_EVENT_NAME='push'), contextlib.redirect_stdout(io.StringIO()) as ci:
                release.metadata(None)
                self.assertEqual('version=1.2.3\nbuild_number=21\nbuild_key=\nreuse_run=\n', ci.getvalue())

    def test_only_main_pushes_build_stable_packages(self):
        for event, ref in [('pull_request', 'refs/pull/123/merge'), ('push', 'refs/heads/topic')]:
            with self.subTest(event=event), patch.dict(os.environ, GITHUB_REF=ref, GITHUB_EVENT_NAME=event,
                    GITHUB_RUN_NUMBER='21', GITHUB_OUTPUT='', ANDROID_SIGNING_PEM_BASE64='unused'), \
                    patch.object(release.subprocess, 'check_output') as gh, contextlib.redirect_stdout(io.StringIO()) as ci:
                release.metadata(None)
                gh.assert_not_called()
                self.assertRegex(ci.getvalue(), r'^version=\d+\.\d+\.\d+-dev\.21\nbuild_number=21\nbuild_key=\nreuse_run=\n$')

    def test_promote_push_artifacts_or_force_full_build(self):
        pem = b'-----BEGIN CERTIFICATE-----\nYWJj\n-----END CERTIFICATE-----'
        env = dict(GITHUB_REF='refs/heads/main', GITHUB_SHA='a' * 40, GITHUB_RUN_NUMBER='21',
                   GITHUB_REPOSITORY='owner/project', GITHUB_EVENT_NAME='push',
                   ANDROID_SIGNING_PEM_BASE64=base64.b64encode(pem).decode())
        with patch.dict(os.environ, env, clear=True), patch.object(release, 'output') as emit, \
                patch.object(release, 'release_version', return_value='1.2.3'), \
                patch.object(release, 'previous_build', return_value=(100, 21)) as lookup:
            release.metadata(None)
            key = emit.call_args.kwargs['build_key']
            self.assertTrue(key)
            lookup.assert_not_called()
            os.environ.update(GITHUB_EVENT_NAME='workflow_dispatch', GITHUB_RUN_NUMBER='22')
            release.metadata(None)
            lookup.assert_called_once_with(key)
            emit.assert_called_with(version='1.2.3', build_number=21, build_key=key, reuse_run=100)
            lookup.reset_mock()
            with patch.dict(os.environ, IGNORE_CACHE='true'):
                release.metadata(None)
                lookup.assert_not_called()
                emit.assert_called_with(version='1.2.3', build_number=22, build_key='', reuse_run='')
            lookup.side_effect = subprocess.CalledProcessError(1, 'gh')
            release.metadata(None)
            self.assertEqual(emit.call_args.kwargs['reuse_run'], '')
            self.assertEqual(emit.call_args.kwargs['build_number'], 22)
            self.assertNotEqual(key, release.build_key('1.2.4'))
            for name in ('GOSWARM_UPDATE_PUBLIC_KEY', 'GOSWARM_SERVER_URL', 'GOSWARM_GOOGLE_LOGIN', 'GOSWARM_GITHUB_LOGIN'):
                with patch.dict(os.environ, {name: 'changed'}):
                    self.assertNotEqual(key, release.build_key('1.2.3'))
            other = base64.b64encode(pem.replace(b'YWJj', b'ZGVm')).decode()
            with patch.dict(os.environ, ANDROID_SIGNING_PEM_BASE64=other):
                self.assertNotEqual(key, release.build_key('1.2.3'))

    def test_reuse_only_complete_trusted_main_push(self):
        run = dict(id=55, run_number=12, event='push', head_branch='main', head_sha='a' * 40,
                   status='completed', conclusion='success', path='.github/workflows/ci.yml',
                   head_repository={'full_name': 'owner/project'})
        bundle = dict(name='release-bundle', expired=False, size_in_bytes=100, digest='sha256:abc',
                      workflow_run={'id': 55})
        docker = dict(bundle, name='docker-linux-matching')
        with patch.dict(os.environ, GITHUB_SHA=run['head_sha'], GITHUB_REPOSITORY='owner/project'), \
                patch.object(release, 'github') as api:
            for change in [dict(event='pull_request'), dict(head_sha='b' * 40), dict(head_branch='other'),
                           dict(head_repository={'full_name': 'fork/project'}), dict(conclusion='failure'),
                           dict(path='other.yml'), dict(status='in_progress')]:
                api.side_effect = [{'workflow_runs': [dict(run, **change)]}]
                self.assertIsNone(release.previous_build('matching'))
            for artifacts in [[bundle], [docker], [bundle, dict(docker, expired=True)],
                              [dict(bundle, workflow_run={'id': 44}), docker], [dict(bundle, digest=None), docker],
                              [bundle, dict(docker, name='docker-linux-old')]]:
                api.side_effect = [{'workflow_runs': [run]}, {'artifacts': artifacts}]
                self.assertIsNone(release.previous_build('matching'))
            api.side_effect = [{'workflow_runs': [run]}, {'artifacts': [bundle, docker]}]
            self.assertEqual(release.previous_build('matching'), (55, 12))

    def test_first_release_and_patch_after_highest_stable_release(self):
        def item(tag, draft=False, prerelease=False):
            return json.dumps(dict(tag_name=tag, draft=draft, prerelease=prerelease))

        history = '\n'.join([item('v1.10.9'), item('v1.9.12'), item('v2.0.0-rc.1'),
                             item('v3.0.0', prerelease=True), item('v4.0.0', draft=True), item('nightly')])
        for requested, rows, expected in [('', '', '1.0.0'), ('  ', history, '1.10.10'),
                                          ('2.0.0', history, '2.0.0'), ('v2.0.0-rc.2', history, '2.0.0-rc.2')]:
            refs = json.dumps([{'ref': 'refs/tags/v' + expected + '-other'}])
            with self.subTest(expected=expected), patch.dict(os.environ, GITHUB_REF='refs/heads/main'), \
                    patch.object(release.subprocess, 'check_output', side_effect=[rows, refs]):
                self.assertEqual(release.release_version(requested, '1.0.0'), expected)

    def test_reject_bad_input_duplicates_and_unavailable_history(self):
        with patch.dict(os.environ, GITHUB_REF='refs/heads/other'), self.assertRaisesRegex(SystemExit, 'main'):
            release.release_version('', '1.0.0')
        with patch.dict(os.environ, GITHUB_REF='refs/heads/main'), patch.object(release.subprocess, 'check_output') as gh:
            for value in ('v', 'vnext', 'v1.2', 'vv1.2.3', '1.2.3/extra', '1.02.3', '1.2.3\ninjected=1'):
                with self.subTest(value=value), self.assertRaisesRegex(SystemExit, 'Invalid version'):
                    release.release_version(value, '1.0.0')
            gh.assert_not_called()
            for draft in (True, False):
                gh.return_value = json.dumps(dict(tag_name='v1.0.0', draft=draft, prerelease=False))
                with self.assertRaisesRegex(SystemExit, 'release or draft'):
                    release.release_version('' if draft else '1.0.0', '1.0.0')
            gh.side_effect = ['', '[{"ref":"refs/tags/v1.0.0"}]']
            with self.assertRaisesRegex(SystemExit, 'already exists'):
                release.release_version('', '1.0.0')
            gh.side_effect = subprocess.CalledProcessError(1, 'gh')
            with self.assertRaises(subprocess.CalledProcessError):
                release.release_version('', '1.0.0')

    def test_draft_pins_the_commit_and_verifies_the_public_assets(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env = dict(GITHUB_EVENT_NAME='workflow_dispatch', GITHUB_SHA='a' * 40, GITHUB_REF='refs/heads/main',
                       GITHUB_STEP_SUMMARY=str(root / 'summary'), GITHUB_OUTPUT=str(root / 'output'))
            for v in ('1.2.3', '1.2.3-rc.1'):
                args = SimpleNamespace(version=v, output=root, notes=root / 'notes')
                assets = []
                names = release.package_names(v) + ['nsgo-update.yaml']
                for name in names:
                    file = root / name
                    file.write_bytes(name.encode())
                    assets.append(dict(name=name, state='uploaded', digest='sha256:' + release.digest(file)))
                data = dict(draft=True, tag_name='v' + v, target_commitish=env['GITHUB_SHA'], prerelease='-' in v,
                            assets=assets, html_url='https://example.org/draft')
                with patch.dict(os.environ, env), patch.object(release.subprocess, 'run') as create, \
                        patch.object(release.subprocess, 'check_output') as gh:
                    gh.side_effect = ['', '[]', '123', json.dumps(data)]
                    release.draft(args)
                    create.assert_called_once()
                    command = create.call_args.args[0]
                    self.assertEqual(command[:7], ['gh', 'release', 'create', 'v' + v, '--draft', '--target', env['GITHUB_SHA']])
                    self.assertEqual('--prerelease' in command, data['prerelease'])
                    self.assertEqual(command[-len(names):], [str(root / n) for n in names])
                    self.assertIn('release_id=123', (root / 'output').read_text())
                    assets[0]['digest'] = 'wrong'
                    gh.side_effect = ['', '[]', '123', json.dumps(data)]
                    with self.assertRaisesRegex(SystemExit, 'mismatched draft'):
                        release.draft(args)
                    gh.side_effect = [json.dumps(data)]
                    with self.assertRaisesRegex(SystemExit, 'release or draft'):
                        release.draft(args)
                    self.assertEqual(create.call_count, 2)

    def test_docker_source_requires_successful_main_build_at_the_published_commit(self):
        with tempfile.TemporaryDirectory() as tmp:
            event = Path(tmp) / 'event.json'
            event.write_text(json.dumps(dict(action='published', release=dict(tag_name='v1.2.3', id=123, draft=False))))
            env = dict(GITHUB_EVENT_PATH=str(event), GITHUB_REF='refs/tags/v1.2.3', GITHUB_SHA='a' * 40,
                       GITHUB_REPOSITORY='owner/repo', GITHUB_OUTPUT='')
            artifact = dict(name='release-123', expired=False, workflow_run=dict(id=42))
            run = dict(event='workflow_dispatch', path='.github/workflows/ci.yml', conclusion='success',
                       head_branch='main', head_repository=dict(full_name='owner/repo'), head_sha=env['GITHUB_SHA'])
            with patch.dict(os.environ, env), patch.object(release, 'github') as gh:
                gh.side_effect = [dict(artifacts=[artifact]), run]
                with contextlib.redirect_stdout(io.StringIO()) as out:
                    release.docker_source(None)
                    self.assertEqual('run_id=42\nversion=1.2.3\n', out.getvalue())
                self.assertEqual(gh.call_args_list[0].args[0], 'actions/artifacts?name=release-123')
                for change in [dict(event='pull_request'), dict(path='other'), dict(conclusion='failure'),
                               dict(head_branch='feature'), dict(head_sha='b' * 40), dict(head_repository=dict(full_name='fork/repo'))]:
                    gh.side_effect = [dict(artifacts=[artifact]), {**run, **change}]
                    with self.assertRaisesRegex(SystemExit, 'successful preparation'):
                        release.docker_source(None)
                for artifacts in ([], [artifact, artifact], [{**artifact, 'expired': True}]):
                    gh.side_effect = [dict(artifacts=artifacts)]
                    with self.assertRaisesRegex(SystemExit, 'unexpired build'):
                        release.docker_source(None)

    def test_publication_rejects_missing_extra_and_corrupted_assets(self):
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp)
            v = '1.2.3'
            names = release.desktop_assets(v)
            names += [f'goswarm-{v}-ios-unsigned.ipa', f'goswarm-{v}-android-arm64-debug.apk']
            names += release.server_assets(v)
            args = SimpleNamespace(version=v, output=tmp)
            for name in names:
                path = output / name
                path.write_bytes(b'fixture artifact')
                release.checksum(path)
            release.verify(args)
            self.assertEqual(len((output / 'SHA256SUMS').read_text().splitlines()), 18)
            worker = output / f'goswarm-web-worker-{v}.tar.gz'
            worker.write_bytes(b'unexpected Worker archive')
            release.checksum(worker)
            with self.assertRaisesRegex(SystemExit, 'unexpected'):
                release.verify(args)
            worker.unlink()
            worker.with_name(worker.name + '.sha256').unlink()
            path.write_bytes(b'corrupted artifact')
            with self.assertRaises(SystemExit):
                release.verify(args)
            release.checksum(path)
            extra = output / 'unexpected-secret.pem'
            extra.write_text('must never publish this file')
            with self.assertRaises(SystemExit):
                release.verify(args)
            extra.unlink()
            path.unlink()
            with self.assertRaises(SystemExit):
                release.verify(args)

    def test_server_rejects_console_from_a_different_version(self):
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / 'nsgo.json').write_text('{"version":"1.0.0"}')
            result = subprocess.run([
                sys.executable, str(release.ROOT / 'scripts/platform/package-server.py'),
                '--web-dir', tmp, '--version', '1.0.1', '--output', tmp,
            ], capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("Web console version '1.0.0' does not match server 1.0.1", result.stderr)

    def test_collects_native_installers_without_repacking_or_publishing_bundles(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = root / 'build/releases'
            source.mkdir(parents=True)
            for name in release.desktop_assets('1.2.3'):
                (source / name).write_bytes(b'native installer fixture: ' + name.encode())
            (source / 'goswarm-1.2.3-windows-x64.zip').write_bytes(b'portable archive')
            args = SimpleNamespace(version='1.2.3', source=str(source.parent), output=str(root / 'out'), targets=','.join(release.DESKTOP))
            release.collect(args)
            names = {p.name for p in (root / 'out').iterdir() if p.suffix != '.sha256'}
            self.assertEqual(names, set(release.desktop_assets('1.2.3')))
            for name in names:
                self.assertEqual((root / 'out' / name).read_bytes(), (source / name).read_bytes())
            (source / 'goswarm-1.2.3-windows-x64-setup.exe').unlink()
            with self.assertRaisesRegex(SystemExit, 'Missing native installer'):
                release.collect(args)


if __name__ == '__main__':
    unittest.main()
