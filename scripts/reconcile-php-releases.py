"""Announce only releases whose public Packagist metadata matches the mirror."""
import importlib.util
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
from urllib.error import HTTPError
from urllib.request import Request, urlopen

spec = importlib.util.spec_from_file_location(
    "php_distribution", Path(__file__).with_name("php-distribution.py"))
distribution = importlib.util.module_from_spec(spec)
spec.loader.exec_module(distribution)

REPO = "Kelcode-Dev/tooley-sdks"
PACKAGE = "kelcode/tooley"
PATTERN = re.compile(r"php/v([0-9]+\.[0-9]+\.[0-9]+)")


def reconcile():
    requested = os.environ.get("REQUESTED_VERSION", "")
    if requested and not distribution.VERSION.fullmatch(requested):
        raise SystemExit("Expected a stable X.Y.Z version")
    tags = distribution.value("tag", "--list", "php/v*", "--sort=version:refname").splitlines()
    if requested and f"php/v{requested}" not in tags:
        raise SystemExit("Requested tag does not exist")
    existing = set(subprocess.check_output(
        ["gh", "api", "--paginate", f"repos/{REPO}/releases?per_page=100",
         "--jq", ".[].tag_name"], text=True).splitlines())
    candidates = [(tag, PATTERN.fullmatch(tag).group(1)) for tag in tags
                  if PATTERN.fullmatch(tag) and tag not in existing
                  and (not requested or tag == f"php/v{requested}")]
    if not candidates:
        print("No outstanding matching release tags.")
        return
    try:
        request = Request(f"https://packagist.org/packages/{PACKAGE}.json",
                          headers={"Accept": "application/json"})
        with urlopen(request, timeout=30) as response:
            package = json.load(response)["package"]
    except HTTPError as error:
        if error.code != 404:
            raise
        if requested:
            raise SystemExit("Package is not indexed by Packagist") from None
        print("Package is not indexed; no releases created.")
        return
    if package["name"] != PACKAGE or package.get("abandoned"):
        raise ValueError("Registry package identity/status mismatch")
    with tempfile.TemporaryDirectory(prefix="php-release-verify-") as work:
        mirror = Path(work) / "mirror"
        for tag, version in candidates:
            versions = package["versions"]
            matches = [item for key, item in versions.items()
                       if key in (version, f"v{version}")]
            if not matches:
                print(f"{tag}: not indexed; no release created.")
                if requested:
                    raise SystemExit(1)
                continue
            if len(matches) != 1:
                raise ValueError("Ambiguous Packagist version")
            item = matches[0]
            ref = f"refs/tags/{tag}"
            if distribution.value("cat-file", "-t", ref) != "tag":
                raise ValueError("Expected annotated source tag")
            distribution.git("merge-base", "--is-ancestor", f"{ref}^{{commit}}", "HEAD")
            data = distribution.release_data(ref)
            if data["version"] != version:
                raise ValueError("Tag/changelog mismatch")
            if not mirror.exists():
                distribution.git("clone", "--no-checkout", "--branch", "main",
                                 distribution.MIRROR, str(mirror), cwd=work)
                distribution.git("fetch", "--tags", "origin", cwd=mirror)
            mirror_ref = f"refs/tags/v{version}"
            if distribution.value("cat-file", "-t", mirror_ref, cwd=mirror) != "tag":
                raise ValueError("Expected annotated mirror tag")
            distribution.git("merge-base", "--is-ancestor", f"{mirror_ref}^{{commit}}",
                             "HEAD", cwd=mirror)
            distribution.verify_mirror_ref(mirror, mirror_ref, data)
            commit = distribution.value("rev-parse", f"{mirror_ref}^{{commit}}", cwd=mirror)
            manifest = json.loads(distribution.git("show", f"{ref}:packages/php/composer.json").stdout)
            source = item["source"]
            dist = item["dist"]
            if (item["name"] != PACKAGE or item["version"] not in (version, f"v{version}")
                    or source["type"] != "git"
                    or source["url"].removesuffix(".git").lower() != distribution.MIRROR.removesuffix(".git").lower()
                    or source["reference"] != commit
                    or dist["type"] != "zip" or dist["reference"] != commit
                    or dist["url"].lower() != f"https://api.github.com/repos/kelcode-dev/tooley-php/zipball/{commit}".lower()
                    or item["require"] != manifest["require"]):
                raise ValueError("Packagist source, distribution or runtime metadata mismatch")
            contract = json.loads(distribution.git("show", f"{ref}:contracts/openapi.json").stdout)["info"]["version"]
            changelog = distribution.value("show", f"{ref}:packages/php/CHANGELOG.md")
            changes = re.search(r"^## " + re.escape(version) + r"\n(.*?)(?=^## |\Z)", changelog, re.M | re.S)
            if not changes or not changes.group(1).strip():
                raise ValueError("Missing release notes")
            notes = Path(work) / "notes.md"
            notes.write_text("\n".join([
                "## Changes", "", changes.group(1).strip(), "", "## Installation", "",
                "~~~sh", f"composer require {PACKAGE}:{version}", "~~~", "",
                f"- [Packagist package](https://packagist.org/packages/{PACKAGE})",
                f"- PHP: {manifest['require']['php']} (64-bit; cURL and JSON)",
                f"- API contract: {contract}",
                f"- Monorepo source commit: {data['source']}",
                f"- [Distribution tag](https://github.com/Kelcode-Dev/tooley-php/tree/v{version})",
                f"- Distribution commit: {commit}", "",
            ]), encoding="utf-8")
            subprocess.run(["gh", "release", "create", tag, "--repo", REPO,
                            "--verify-tag", "--latest=false", "--title",
                            f"PHP SDK v{version}", "--notes-file", str(notes)], check=True)


if __name__ == "__main__":
    reconcile()
