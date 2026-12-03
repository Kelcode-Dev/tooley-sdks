"""Prepare and publish a release-only mirror without running package code."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
MIRROR = "https://github.com/Kelcode-Dev/tooley-php.git"
PREFIX = "packages/php/"
VERSION = re.compile(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)", re.ASCII)
FIXED = {"composer.json", "README.md", "CHANGELOG.md", "LICENSE"}


def git(*args, cwd=ROOT, check=True):
    return subprocess.run(
        ["git", "-c", "core.hooksPath=/dev/null",
         "-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential",
         *args], cwd=cwd, check=check, stdout=subprocess.PIPE,
        env={**os.environ, "GIT_TERMINAL_PROMPT": "0"},
    )


def value(*args, cwd=ROOT):
    return git(*args, cwd=cwd).stdout.decode().strip()


def allowed(name):
    return name in FIXED or re.fullmatch(r"src/[A-Za-z][A-Za-z0-9_]*\.php", name)


def tree_files(ref, prefix="", cwd=ROOT):
    entries = git("ls-tree", "-r", "-z", ref, "--", prefix or ".", cwd=cwd).stdout
    files = {}
    for entry in entries.split(b"\0"):
        if not entry:
            continue
        meta, path = entry.decode().split("\t", 1)
        mode, kind, _ = meta.split()
        name = path.removeprefix(prefix)
        if prefix and not (name in FIXED or name.startswith("src/")):
            continue
        if mode != "100644" or kind != "blob" or not allowed(name):
            raise ValueError("Unexpected distribution file or mode")
        files[name] = git("show", f"{ref}:{path}", cwd=cwd).stdout
    if not FIXED <= files.keys() or "src/TooleyClient.php" not in files:
        raise ValueError("Distribution is incomplete")
    return files


def encode(files):
    return {path: base64.b64encode(data).decode("ascii") for path, data in sorted(files.items())}


def release_data(ref="HEAD", require_tag=False, preview=False):
    commit = value("rev-parse", f"{ref}^{{commit}}")
    files = tree_files(commit, PREFIX)
    manifest = json.loads(files["composer.json"])
    if manifest["name"] != "kelcode/tooley" or "version" in manifest:
        raise ValueError("Composer identity mismatch; version must be tag-derived")
    heading = re.search(r"^## ([^\n]+)$", files["CHANGELOG.md"].decode(), re.M)
    version = heading.group(1) if heading else ""
    if preview:
        # A dry run is not a release; allow work-in-progress changelogs.
        version = "0.0.0"
    elif not VERSION.fullmatch(version):
        raise ValueError("First changelog heading must be a stable release version")
    if require_tag:
        tag = f"refs/tags/php/v{version}"
        if os.environ.get("GITHUB_REF") != tag:
            raise ValueError("Release tag must match the first changelog version")
        if value("cat-file", "-t", tag) != "tag":
            raise ValueError("Expected annotated release tag")
        if value("rev-parse", f"{tag}^{{commit}}") != commit:
            raise ValueError("Tag does not identify checked-out source")
        git("merge-base", "--is-ancestor", commit, "refs/remotes/origin/main")
    return {"version": version, "source": commit, "files": encode(files)}


def canonical(data):
    return (json.dumps(data, sort_keys=True, separators=(",", ":")) + "\n").encode()


def source_marker(data):
    return f"Source-Commit: {data['source']}"


def verify_mirror_ref(cwd, ref, data):
    if encode(tree_files(ref, cwd=cwd)) != data["files"]:
        raise ValueError("Mirror tree does not match validated source")
    if source_marker(data) not in value("show", "-s", "--format=%B", f"{ref}^{{commit}}", cwd=cwd).splitlines():
        raise ValueError("Mirror provenance does not match source")


def mirror(data, repository=MIRROR):
    version = data["version"]
    if not VERSION.fullmatch(version):
        raise ValueError("Invalid release version")
    tag = f"v{version}"
    ref = f"refs/tags/{tag}"
    with tempfile.TemporaryDirectory(prefix="tooley-php-mirror-") as work:
        checkout = Path(work) / "mirror"
        git("clone", "--branch", "main", repository, str(checkout), cwd=work)
        git("fetch", "--tags", "origin", cwd=checkout)
        if git("show-ref", "--verify", "--quiet", ref, cwd=checkout, check=False).returncode == 0:
            if value("cat-file", "-t", ref, cwd=checkout) != "tag":
                raise ValueError("Existing mirror tag is not annotated")
            verify_mirror_ref(checkout, ref, data)
            git("merge-base", "--is-ancestor", f"{ref}^{{commit}}", "HEAD", cwd=checkout)
            print(f"{tag} already mirrored with identical source; no changes.")
            return
        for existing in value("tag", "--list", "v*", cwd=checkout).splitlines():
            if VERSION.fullmatch(existing[1:]) and tuple(map(int, existing[1:].split("."))) >= tuple(map(int, version.split("."))):
                raise ValueError("Refusing out-of-order mirror release")
        git("config", "user.name", "Kelcode PHP release automation", cwd=checkout)
        git("config", "user.email", "tooley-php-release@users.noreply.github.com", cwd=checkout)
        git("config", "core.autocrlf", "false", cwd=checkout)
        git("rm", "-r", "--ignore-unmatch", ".", cwd=checkout)
        for name, content in data["files"].items():
            if not allowed(name):
                raise ValueError("Unsafe distribution path")
            path = checkout / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(base64.b64decode(content, validate=True))
        git("add", "--all", cwd=checkout)
        message = f"Release kelcode/tooley {version}\n\n{source_marker(data)}"
        git("commit", "--no-gpg-sign", "-m", message, cwd=checkout)
        verify_mirror_ref(checkout, "HEAD", data)
        git("-c", "tag.gpgSign=false", "tag", "-a", tag, "-m", message, cwd=checkout)
        git("push", "--atomic", "origin", "HEAD:refs/heads/main", ref, cwd=checkout)
        print(f"Mirrored {tag} from {data['source']}")


def self_test(data):
    with tempfile.TemporaryDirectory(prefix="tooley-php-dry-run-") as work:
        root = Path(work)
        seed = root / "seed"
        seed.mkdir()
        remote = root / "mirror.git"
        git("init", "--bare", "--initial-branch=main", str(remote), cwd=root)
        git("init", "--initial-branch=main", cwd=seed)
        git("config", "user.name", "Release test", cwd=seed)
        git("config", "user.email", "test@example.invalid", cwd=seed)
        (seed / "README.md").write_text("Distribution mirror\n")
        git("add", "README.md", cwd=seed)
        git("commit", "--no-gpg-sign", "-m", "Initial mirror", cwd=seed)
        git("push", str(remote), "main", cwd=seed)
        mirror(data, str(remote))
        before = value("show-ref", cwd=remote)
        mirror(data, str(remote))
        if before != value("show-ref", cwd=remote):
            raise AssertionError("Identical retry modified refs")
        conflicting = {**data, "source": "0" * len(data["source"])}
        try:
            mirror(conflicting, str(remote))
        except ValueError:
            pass
        else:
            raise AssertionError("Conflicting release was accepted")
        if before != value("show-ref", cwd=remote):
            raise AssertionError("Conflict modified refs")
        print("Mirror export, atomic push, idempotent replay and conflicting tag rejection passed")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("operation", choices=["prepare", "publish", "self-test"])
    parser.add_argument("bundle", type=Path)
    parser.add_argument("--release", action="store_true")
    args = parser.parse_args()
    release = args.release or args.operation == "publish"
    data = release_data(require_tag=release, preview=not release)
    payload = canonical(data)
    if args.operation == "prepare":
        args.bundle.parent.mkdir(parents=True, exist_ok=True)
        args.bundle.write_bytes(payload)
        print("Distribution bundle SHA-256:", hashlib.sha256(payload).hexdigest())
    else:
        if args.bundle.read_bytes() != payload:
            raise ValueError("Transferred artefact differs from exact checked-out source")
        if args.operation == "self-test":
            self_test(data)
        else:
            if not os.environ.get("GH_TOKEN"):
                raise ValueError("Missing scoped mirror installation token")
            mirror(data)


if __name__ == "__main__":
    main()
