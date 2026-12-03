"""Verify native Go module releases; never create, move or delete source tags."""
import argparse
import base64
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
REPO = "Kelcode-Dev/tooley-sdks"
MODULE = f"github.com/{REPO}/packages/go"
PREFIX = "packages/go/"
PATTERN = re.compile(r"v(0|1)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
SUM = re.compile(r"h1:[A-Za-z0-9+/]{43}=")


def run(*args, cwd=ROOT, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env)


def git(*args):
    return run("git", *args).decode().strip()


def validate(ref, version, tagged):
    if not PATTERN.fullmatch(version):
        raise ValueError("Expected a stable v0.x.y or v1.x.y module version")
    if tagged:
        if ref != f"refs/tags/{PREFIX}{version}" or git("cat-file", "-t", ref) != "tag":
            raise ValueError("Expected an annotated module release tag")
        subprocess.run(["git", "merge-base", "--is-ancestor", f"{ref}^{{commit}}",
                        "refs/remotes/origin/main"], cwd=ROOT, check=True)
    commit = git("rev-parse", f"{ref}^{{commit}}")
    files = {}
    for entry in run("git", "ls-tree", "-r", "-z", commit, "--", PREFIX).split(b"\0"):
        if not entry:
            continue
        metadata, path = entry.decode().split("\t", 1)
        mode, kind, _ = metadata.split()
        if mode != "100644" or kind != "blob":
            raise ValueError("Unexpected module tree entry")
        files[path.removeprefix(PREFIX)] = run("git", "show", f"{commit}:{path}")
    manifest = files["go.mod"].decode()
    match = re.fullmatch(r"module " + re.escape(MODULE) + r"\n\ngo (1\.[0-9]+\.[0-9]+)\n", manifest)
    if not match:
        raise ValueError("Module identity or dependency-free manifest mismatch")
    changelog = files["CHANGELOG.md"].decode()
    if re.search(r"^## ([^\n]+)$", changelog, re.M).group(1) != version[1:]:
        raise ValueError("First changelog heading must match release version")
    changes = re.search(r"^## " + re.escape(version[1:]) + r"\n(.*?)(?=^## |\Z)",
                        changelog, re.M | re.S).group(1).strip()
    if not changes or "LICENSE" not in files:
        raise ValueError("Missing release notes or licence")
    contract = json.loads(run("git", "show", f"{commit}:contracts/openapi.json"))["info"]["version"]
    return commit, files, match.group(1), changes, contract


def public_download(version, files, runtime, consumer=False):
    with tempfile.TemporaryDirectory(prefix="tooley-go-release-") as work:
        root = Path(work)
        env = {**os.environ, "GOENV": "off", "GOTOOLCHAIN": "local", "GOWORK": "off",
               "GOFLAGS": "", "GOPROXY": "https://proxy.golang.org", "GOSUMDB": "sum.golang.org",
               "GOPRIVATE": "", "GONOPROXY": "none", "GONOSUMDB": "none", "GOINSECURE": "",
               "GOVCS": "*:off", "GOMODCACHE": str(root / "cache"), "GOTELEMETRY": "off",
               "GOAUTH": "off", "GIT_TERMINAL_PROMPT": "0"}
        # No release credentials or direct-VCS fallback are used for module retrieval.
        env.pop("GH_TOKEN", None)
        env.pop("GITHUB_TOKEN", None)
        (root / "go.mod").write_text(f"module test.invalid/consumer\n\ngo {runtime}\n\nrequire {MODULE} {version}\n")
        data = json.loads(run("go", "mod", "download", "-json", f"{MODULE}@{version}", cwd=root, env=env))
        if data.get("Error") or data["Path"] != MODULE or data["Version"] != version:
            raise ValueError("Public module identity mismatch")
        for key in ("Sum", "GoModSum"):
            if not SUM.fullmatch(data[key]) or len(base64.b64decode(data[key][3:], validate=True)) != 32:
                raise ValueError("Missing authenticated module checksum")
        if Path(data["GoMod"]).read_bytes() != files["go.mod"]:
            raise ValueError("Public module manifest differs from tagged source")
        with zipfile.ZipFile(data["Zip"]) as archive:
            prefix = f"{MODULE}@{version}/"
            expected = {prefix + name for name in files}
            if len(archive.namelist()) != len(expected) or set(archive.namelist()) != expected:
                raise ValueError("Public module archive file set differs from tagged source")
            for path, contents in files.items():
                if archive.read(prefix + path) != contents:
                    raise ValueError("Public module archive differs from tagged source")
        if consumer:
            (root / "main.go").write_text('package main\nimport tooley "' + MODULE +
                                          '"\nfunc main() { if _, err := tooley.NewClient(tooley.Config{}); err != nil { panic(err) } }\n')
            run("go", "run", "-mod=readonly", ".", cwd=root, env=env)
            run("go", "mod", "verify", cwd=root, env=env)
        return data["Sum"], data["GoModSum"]


def reconcile(requested):
    if requested and not PATTERN.fullmatch(requested):
        raise ValueError("Specify a stable version including the v prefix")
    tags = git("tag", "--list", PREFIX + "v*", "--sort=version:refname").splitlines()
    if requested and PREFIX + requested not in tags:
        raise ValueError("Requested tag does not exist")
    existing = set(run("gh", "api", "--paginate", f"repos/{REPO}/releases?per_page=100",
                       "--jq", ".[].tag_name").decode().splitlines())
    for tag in tags:
        version = tag.removeprefix(PREFIX)
        if not PATTERN.fullmatch(version) or (requested and requested != version):
            continue
        if tag in existing:
            print(f"{tag}: existing release left unchanged")
            continue
        ref = "refs/tags/" + tag
        commit, files, runtime, changes, contract = validate(ref, version, True)
        # Scheduled and manual reconciliation cannot bypass the tagged CI gate.
        runs = json.loads(run("gh", "api", f"repos/{REPO}/actions/runs?head_sha={commit}&event=push&per_page=100"))["workflow_runs"]
        if not any(item["path"].split("@", 1)[0] == ".github/workflows/go-ci.yaml"
                   and item["head_sha"] == commit and item["head_branch"] == tag
                   and item["event"] == "push" and item["conclusion"] == "success" for item in runs):
            print(f"{tag}: successful tagged Go CI not found; leaving unpublished announcement")
            if requested:
                raise SystemExit(1)
            continue
        module_sum, manifest_sum = public_download(version, files, runtime)
        lines = ["## Changes", "", changes, "", "## Installation", "",
                 "~~~sh", f"go get {MODULE}@{version}", "~~~", "",
                 f"- [Go package documentation](https://pkg.go.dev/{MODULE}@{version})",
                 f"- Go: {runtime}+", f"- API contract: {contract}",
                 f"- Source commit: `{commit}`", "", "## Go checksums", "",
                 f"- Module: `{module_sum}`", f"- go.mod: `{manifest_sum}`", ""]
        with tempfile.TemporaryDirectory() as work:
            notes = Path(work) / "notes.md"
            notes.write_text("\n".join(lines))
            subprocess.run(["gh", "release", "create", tag, "--repo", REPO,
                            "--verify-tag", "--latest=false", "--title", f"Go SDK {version}",
                            "--notes-file", str(notes)], check=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=["preflight", "verify", "reconcile"])
    parser.add_argument("--version", default="")
    args = parser.parse_args()
    if args.mode == "reconcile":
        reconcile(args.version)
        return
    tagged = args.mode == "verify"
    ref = os.environ["GITHUB_REF"] if tagged else "HEAD"
    version = ref.removeprefix("refs/tags/" + PREFIX) if tagged else args.version
    commit, files, runtime, _, _ = validate(ref, version, tagged)
    if commit != git("rev-parse", "HEAD"):
        raise ValueError("Checked-out revision differs from requested release")
    if tagged:
        module_sum, manifest_sum = public_download(version, files, runtime, consumer=True)
        print(f"{version}: public proxy, checksum database, exact archive and clean consumer verified")
        print(f"Module: {module_sum}\ngo.mod: {manifest_sum}")
    else:
        print(f"{version}: release metadata validated for {commit}")


if __name__ == "__main__":
    main()
