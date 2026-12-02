"""Announce published stable Python releases; never upload distributions or move tags."""
import json
import os
import re
import subprocess
import tempfile
import tomllib
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

REPO = "Kelcode-Dev/tooley-sdks"
PACKAGE = "kelcode-tooley"
PATTERN = re.compile(r"python/v([0-9]+\.[0-9]+\.[0-9]+)")


def command(*args):
    return subprocess.check_output(args, text=True)


def reconcile():
    requested = os.environ.get("REQUESTED_VERSION", "")
    if requested and not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", requested):
        raise SystemExit("Expected a stable version in X.Y.Z form")
    tags = command("git", "tag", "--list", "python/v*", "--sort=version:refname").splitlines()
    if requested and f"python/v{requested}" not in tags:
        raise SystemExit("Requested release tag does not exist")
    existing = set(command("gh", "api", "--paginate",
                           f"repos/{REPO}/releases?per_page=100",
                           "--jq", ".[].tag_name").splitlines())
    for tag in tags:
        match = PATTERN.fullmatch(tag)
        if not match:
            continue
        version = match.group(1)
        if requested and version != requested:
            continue
        if tag in existing:
            print(f"{tag}: GitHub release already exists; leaving it unchanged.")
            continue
        try:
            request = Request(f"https://pypi.org/pypi/{PACKAGE}/{version}/json",
                              headers={"Accept": "application/json"})
            with urlopen(request, timeout=30) as response:
                data = json.load(response)
        except HTTPError as error:
            if error.code != 404:
                raise
            print(f"{tag}: not publicly available on PyPI; no release created.")
            if requested:
                raise SystemExit(1) from None
            continue
        info = data["info"]
        if (info["name"] != PACKAGE or info["version"] != version
                or info["project_urls"]["Repository"].lower() != f"https://github.com/{REPO}".lower()):
            raise SystemExit(f"{tag}: registry identity mismatch")
        expected = {f"kelcode_tooley-{version}-py3-none-any.whl": "bdist_wheel",
                    f"kelcode_tooley-{version}.tar.gz": "sdist"}
        files = data["urls"]
        if ({file["filename"]: file["packagetype"] for file in files} != expected
                or len(files) != len(expected)
                or any(file.get("yanked") or not re.fullmatch(r"[a-f0-9]{64}", file["digests"]["sha256"])
                       for file in files)):
            raise SystemExit(f"{tag}: missing, yanked or invalid distribution metadata")
        ref = f"refs/tags/{tag}"
        if command("git", "cat-file", "-t", ref).strip() != "tag":
            raise SystemExit(f"{tag}: expected an annotated tag")
        subprocess.run(["git", "merge-base", "--is-ancestor", f"{ref}^{{commit}}", "HEAD"], check=True)
        project = tomllib.loads(command("git", "show", f"{ref}:packages/python/pyproject.toml"))["project"]
        if (project["name"] != PACKAGE or project["version"] != version
                or project["requires-python"] != info["requires_python"]):
            raise SystemExit(f"{tag}: tagged package metadata mismatch")
        contract = json.loads(command("git", "show", f"{ref}:contracts/openapi.json"))["info"]["version"]
        changelog = command("git", "show", f"{ref}:packages/python/CHANGELOG.md")
        changes = re.search(r"^## " + re.escape(version) + r"(?:[ \t][^\n]*)?\n(.*?)(?=^## |\Z)",
                            changelog, re.M | re.S)
        if not changes or not changes.group(1).strip():
            raise SystemExit(f"{tag}: missing changelog section")
        lines = ["## Changes", "", changes.group(1).strip(), "", "## Installation", "",
                 "~~~sh", f"pip install {PACKAGE}=={version}", "~~~", "",
                 f"- [Published PyPI package](https://pypi.org/project/{PACKAGE}/{version}/)",
                 f"- Python: {project['requires-python']}",
                 f"- Tooley commercial API contract: {contract}", "", "## Distribution SHA-256 checksums", ""]
        lines += [f"- `{file['filename']}`: `{file['digests']['sha256']}`"
                  for file in sorted(files, key=lambda item: item["filename"])]
        with tempfile.TemporaryDirectory() as directory:
            notes = Path(directory) / "notes.md"
            notes.write_text("\n".join(lines) + "\n", encoding="utf-8")
            subprocess.run(["gh", "release", "create", tag, "--repo", REPO,
                            "--verify-tag", "--latest=false", "--title",
                            f"Python SDK v{version}", "--notes-file", str(notes)], check=True)


if __name__ == "__main__":
    reconcile()
