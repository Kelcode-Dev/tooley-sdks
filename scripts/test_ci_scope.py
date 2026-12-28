"""Offline routing regression tests for both repository object formats."""
from pathlib import Path
import subprocess
import tempfile
import unittest

from ci_scope import LANGUAGES, classify, select

ALL = set(LANGUAGES)


class ScopeTests(unittest.TestCase):
    def test_classification(self):
        for language in LANGUAGES:
            with self.subTest(language=language):
                self.assertEqual(classify([f"packages/{language}/README.md".encode()]), ({"go", "cli"} if language == "go" else {language}))
        self.assertEqual(classify([b"README.md", b"CONTRIBUTING.md", b"docs/ARCHITECTURE.md"]), set())
        self.assertEqual(classify([b"packages/js/package.json", b"packages/go/go.mod"]), {"js", "go", "cli"})
        self.assertEqual(classify([b"packages/cli/go.mod"]), {"cli"})
        for sdk in set(LANGUAGES) - {"cli", "go"}:
            with self.subTest(unrelated_sdk=sdk):
                self.assertEqual(classify([f"packages/{sdk}/README.md".encode()]), {sdk})
        self.assertEqual(classify([b"packages/cli/go.sum", b"packages/go/client.go"]), {"cli", "go"})
        for shared in (b"contracts/openapi.json", b".github/workflows/go-ci.yaml", b"scripts/ci_scope.py",
                       b".devcontainer/Dockerfile", b"LICENSE", b"packages/new/tool", b"docs/build.py"):
            with self.subTest(shared=shared):
                self.assertEqual(classify([b"packages/js/file", shared]), ALL)

    def test_git_comparison(self):
        for object_format in ("sha1", "sha256"):
            with self.subTest(object_format=object_format), tempfile.TemporaryDirectory() as work:
                root = Path(work)

                def git(*args):
                    return subprocess.check_output(["git", *args], cwd=root, stderr=subprocess.DEVNULL).decode().strip()

                def commit():
                    git("add", "--all")
                    git("-c", "user.name=CI test", "-c", "user.email=test@example.invalid", "commit", "--no-gpg-sign", "-qm", "fixture")
                    return git("rev-parse", "HEAD")

                def put(name):
                    path = root / name
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text("fixture\n")

                git("init", "-q", "--initial-branch=main", f"--object-format={object_format}")
                put("packages/js/old.txt")
                put("README.md")
                base = commit()
                put("packages/python/new.txt")
                commit()
                git("mv", "packages/js/old.txt", "packages/python/renamed.txt")
                (root / "README.md").unlink()
                head = commit()
                event = {"before": base, "after": head}
                self.assertEqual(select("push", event, "refs/heads/main", head, root)[0], {"js", "python"})
                self.assertEqual(select("pull_request", {"pull_request": {"base": {"sha": base}}},
                                        "refs/pull/1/merge", head, root)[0], {"js", "python"})
                for name, payload, ref, sha in (
                    ("push", {"before": "0" * len(base), "after": head}, "refs/heads/main", head),
                    ("push", event, "refs/heads/main", base),
                    ("push", {"before": head, "after": head}, "refs/heads/main", head),
                    ("pull_request", {}, "refs/pull/1/merge", head),
                    ("workflow_dispatch", {}, "refs/heads/main", head),
                    ("push", event, "refs/tags/packages/go/v0.1.0", head),
                ):
                    self.assertEqual(select(name, payload, ref, sha, root)[0], ALL)
                put("docs/notes.md")
                docs_head = commit()
                self.assertEqual(select("push", {"before": head, "after": docs_head},
                                        "refs/heads/main", docs_head, root)[0], set())
                previous = docs_head
                for language in (*sorted(ALL - {"cli"}), "cli"):
                    put(f"packages/{language}/routing.txt")
                    current = commit()
                    self.assertEqual(select("push", {"before": previous, "after": current},
                                            "refs/heads/main", current, root)[0], ({"go", "cli"} if language == "go" else {language}))
                    self.assertEqual(select("pull_request", {"pull_request": {"base": {"sha": previous}}},
                                            "refs/pull/1/merge", current, root)[0], ({"go", "cli"} if language == "go" else {language}))
                    previous = current


if __name__ == "__main__":
    unittest.main()
