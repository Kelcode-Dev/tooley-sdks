"""Offline release policy and tamper/failure regression tests."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import cli_release as release

VERSION = "v0.1.0"
TAG = release.release_tag(VERSION)
REF = "refs/tags/" + TAG
COMMIT = "a" * 64


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        for name in release.asset_names(VERSION)[:-1]:
            (self.root / name).write_text(name)
        (self.root / "SHA256SUMS").write_text("".join(
            f"{release.digest(self.root / name)}  {name}\n"
            for name in release.asset_names(VERSION)[:-1]))
        (self.root / "release-notes.md").write_text("Release notes")
        self.paths = release.verify_bundle(self.root, VERSION)
        self.assets = [{"name": p.name, "size": p.stat().st_size, "state": "uploaded",
                        "digest": "sha256:" + release.digest(p)} for p in self.paths]

    def test_versions(self):
        for v in ("v0.1.0", "v1.0.0"):
            self.assertEqual(len(release.asset_names(v)), 7)
        for v in ("v2.0.0", "v0.01.0", "v0.0.1-rc.1", "../v0.0.1", "v0.0.1\n"):
            with self.subTest(v=v), self.assertRaises(ValueError):
                release.release_tag(v)

    def test_bundle_rejects_extra_missing_and_modified_files(self):
        extra = self.root / "unexpected"
        extra.touch()
        with self.assertRaises(ValueError):
            release.verify_bundle(self.root, VERSION)
        extra.unlink()
        p = self.paths[0]
        original = p.read_bytes()
        p.unlink()
        with self.assertRaises(ValueError):
            release.verify_bundle(self.root, VERSION)
        p.write_bytes(original + b"modified")
        with self.assertRaises(ValueError):
            release.verify_bundle(self.root, VERSION)

    def test_remote_assets(self):
        release.verify_remote_assets(self.assets, self.paths)
        for field, value in (("digest", None), ("size", 0), ("state", "new")):
            with self.subTest(field=field), self.assertRaises(ValueError):
                release.verify_remote_assets([{**self.assets[0], field: value}, *self.assets[1:]], self.paths)
        with self.assertRaises(ValueError):
            release.verify_remote_assets(self.assets[:-1], self.paths)

    def test_build_metadata(self):
        info = {"Path": release.MODULE + "/cmd/tooley",
                "Main": {"Path": release.MODULE, "Version": VERSION, "Sum": "cli"},
                "Deps": [{"Path": release.SDK, "Version": "v0.2.0", "Sum": "sdk"}] +
                        [{"Path": path, "Version": release.DEPENDENCIES[path][0], "Sum": "dep"}
                         for path in (release.KEYRING, release.X_SYS, release.WINCRED)],
                "Settings": [{"Key": k, "Value": v} for k, v in
                             {"GOOS": "windows", "GOARCH": "arm64", "CGO_ENABLED": "0"}.items()]}
        sums = {(path, version): "dep" for path, (version, _) in release.DEPENDENCIES.items()}
        release.verify_build_info(info, VERSION, "v0.2.0", "windows", "arm64", "cli", "sdk", sums)
        with self.assertRaises(ValueError):
            release.verify_build_info(info, VERSION, "v0.2.0", "windows", "arm64", "cli", "sdk", {})
        with self.assertRaises(ValueError):
            release.verify_build_info(info, VERSION, "v0.2.0", "linux", "arm64")
        with self.assertRaises(ValueError):
            release.verify_build_info(info, VERSION, "v0.3.0", "windows", "arm64")
        with self.assertRaises(ValueError):
            release.verify_build_info(info, VERSION, "v0.2.0", "windows", "arm64", "other", "sdk")

    def exercise(self, *, existing=False, bad_attestation=False, bad_asset=False, bad_tag=False, event="push"):
        calls = []
        draft = ["123", TAG, "true"]
        rows = [draft] if existing else [None, draft, draft]
        def run(*args, **kwargs):
            calls.append(args)
            if bad_attestation and args[:3] == ("gh", "attestation", "verify"):
                raise subprocess.CalledProcessError(1, args)
        def verify_tag(*args):
            if bad_tag:
                raise ValueError("wrong tag")
        assets = [dict(a) for a in self.assets]
        if bad_asset:
            assets[0]["digest"] = None
        with patch.dict(os.environ, {"GITHUB_REPOSITORY": release.REPO, "GITHUB_EVENT_NAME": event,
                                     "GITHUB_REF": REF}), patch.object(release, "run", side_effect=run), \
                patch.object(release, "git", return_value=COMMIT), \
                patch.object(release, "verify_remote_tag", side_effect=verify_tag), \
                patch.object(release, "find_release", side_effect=rows), \
                patch.object(release, "gh", return_value=json.dumps(assets)):
            if existing or bad_attestation or bad_asset or bad_tag or event != "push":
                with self.assertRaises((ValueError, subprocess.CalledProcessError)):
                    release.publish(VERSION, REF, self.root, COMMIT)
            else:
                release.publish(VERSION, REF, self.root, COMMIT)
        return [args[:3] for args in calls]

    def test_publication_gates(self):
        for option in ("existing", "bad_attestation", "bad_tag"):
            with self.subTest(option=option):
                calls = self.exercise(**{option: True})
                self.assertNotIn(("gh", "release", "create"), calls)
                self.assertNotIn(("gh", "release", "edit"), calls)
        self.assertEqual(self.exercise(event="pull_request"), [])
        calls = self.exercise(bad_asset=True)
        self.assertIn(("gh", "release", "create"), calls)
        self.assertNotIn(("gh", "release", "edit"), calls)
        calls = self.exercise()
        self.assertEqual(calls, [("gh", "attestation", "verify")] * 8 +
                         [("gh", "release", "create"), ("gh", "release", "edit")])


if __name__ == "__main__":
    unittest.main()
