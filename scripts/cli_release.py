"""Build and publish the CLI release. Never create, update or delete tags."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
REPO = "Kelcode-Dev/tooley-sdks"
MODULE = f"github.com/{REPO}/packages/cli"
SDK = f"github.com/{REPO}/packages/go"
WORKFLOW = f"{REPO}/.github/workflows/cli-ci.yaml"
VERSION = re.compile(r"v[01]\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
OID = re.compile(r"(?:[a-f0-9]{40}|[a-f0-9]{64})")
SUM = re.compile(r"h1:[A-Za-z0-9+/]{43}=")
TARGETS = [(os_, arch) for os_ in ("linux", "darwin", "windows") for arch in ("amd64", "arm64")]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def output(*args, cwd=ROOT, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env)


def run(*args, cwd=ROOT, env=None):
    subprocess.run(args, cwd=cwd, env=env, check=True)


def git(*args):
    return output("git", *args).decode().strip()


def release_tag(version):
    require(VERSION.fullmatch(version), "Invalid CLI release version")
    return "packages/cli/" + version


def archive_name(version, os_, arch):
    return f"tooley-{version}-{os_}-{arch}" + (".zip" if os_ == "windows" else ".tar.gz")


def asset_names(version):
    release_tag(version)
    return sorted(archive_name(version, *target) for target in TARGETS) + ["SHA256SUMS"]


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def verify_bundle(directory, version):
    names = asset_names(version)
    require({p.name for p in directory.iterdir()} == set(names + ["release-notes.md"]),
            "Unexpected release bundle contents")
    for name in names + ["release-notes.md"]:
        p = directory / name
        require(p.is_file() and not p.is_symlink() and p.stat().st_size > 0, "Invalid release bundle file")
    expected = "".join(f"{digest(directory / name)}  {name}\n" for name in names[:-1])
    require((directory / "SHA256SUMS").read_text() == expected, "Archive checksum mismatch")
    return [directory / name for name in names]


def source_files(version, ref):
    tag = release_tag(version)
    require(ref == "refs/tags/" + tag and git("cat-file", "-t", ref) == "tag",
            "Expected annotated CLI release tag")
    commit = git("rev-parse", ref + "^{commit}")
    require(OID.fullmatch(commit) and commit == git("rev-parse", "HEAD"), "Checkout differs from release tag")
    run("git", "merge-base", "--is-ancestor", commit, "refs/remotes/origin/main")
    files = {}
    for entry in output("git", "ls-tree", "-r", "-z", commit, "--", "packages/cli/").split(b"\0"):
        if not entry:
            continue
        metadata, path = entry.decode().split("\t", 1)
        mode, kind, _ = metadata.split()
        require(mode == "100644" and kind == "blob", "Unexpected CLI module tree entry")
        files[path.removeprefix("packages/cli/")] = output("git", "show", f"{commit}:{path}")
    changelog = files["CHANGELOG.md"].decode()
    headings = re.findall(r"^## ([^\n]+)$", changelog, re.M)
    require(headings and headings[0] == version[1:], "First changelog heading must match release version")
    changes = re.search(r"^## " + re.escape(version[1:]) + r"\n(.*?)(?=^## |\Z)", changelog, re.M | re.S).group(1).strip()
    require(changes, "Empty release notes")
    return commit, files, changes


def public_environment(work):
    env = {**os.environ, "GOENV": "off", "GOTOOLCHAIN": "local", "GOWORK": "off",
           "GOFLAGS": "", "GOPROXY": "https://proxy.golang.org", "GOSUMDB": "sum.golang.org",
           "GOPRIVATE": "", "GONOPROXY": "none", "GONOSUMDB": "none", "GOINSECURE": "",
           "GOVCS": "*:off", "GOMODCACHE": str(work / "cache"), "GOPATH": str(work / "gopath"),
           "GOTELEMETRY": "off", "GOAUTH": "off", "GIT_TERMINAL_PROMPT": "0", "CGO_ENABLED": "0"}
    for name in ("GH_TOKEN", "GITHUB_TOKEN", "GOBIN", "GOOS", "GOARCH"):
        env.pop(name, None)
    return env


def download(module, version, work, env):
    data = json.loads(output("go", "mod", "download", "-json", f"{module}@{version}", cwd=work, env=env))
    require(not data.get("Error") and data["Path"] == module and data["Version"] == version,
            "Public module identity mismatch")
    require(all(SUM.fullmatch(data[key]) for key in ("Sum", "GoModSum")), "Missing authenticated Go checksums")
    return data


def verify_module(data, files, version):
    require(Path(data["GoMod"]).read_bytes() == files["go.mod"], "Public module manifest mismatch")
    prefix = MODULE + "@" + version + "/"
    with zipfile.ZipFile(data["Zip"]) as archive:
        require(sorted(archive.namelist()) == sorted(prefix + name for name in files), "Public module file set mismatch")
        for name, content in files.items():
            require(archive.read(prefix + name) == content, "Public module source mismatch")


# Explicitly reviewed runtime modules. Keep this list in sync with the
# CLI manifest; release builds never accept local module replacements.
KEYRING = "github.com/zalando/go-keyring"
X_SYS = "golang.org/x/sys"
WINCRED = "github.com/danieljoos/wincred"
DBUS = "github.com/godbus/dbus/v5"
DEPENDENCIES = {KEYRING: ("v0.2.9", False), X_SYS: ("v0.27.0", False),
                WINCRED: ("v1.2.3", True), DBUS: ("v5.2.2", True)}


def sdk_requirement(manifest):
    require(manifest["Module"]["Path"] == MODULE and not manifest.get("Replace") and not manifest.get("Exclude"),
            "Unexpected CLI module identity or replacement/exclusion")
    requirements = manifest.get("Require", [])
    actual = {r["Path"]: (r["Version"], r.get("Indirect", False)) for r in requirements}
    sdk = actual.pop(SDK, ("", True))
    require(len(requirements) == len(DEPENDENCIES) + 1 and actual == DEPENDENCIES
            and not sdk[1] and VERSION.fullmatch(sdk[0]),
            "Unexpected CLI runtime dependency manifest")
    return sdk[0]


def verify_build_info(info, version, sdk_version, os_, arch, cli_sum=None, sdk_sum=None, dependency_sums=None):
    main = info.get("Main", {})
    require(info.get("Path") == MODULE + "/cmd/tooley" and main.get("Path") == MODULE
            and main.get("Version") == version and not main.get("Replace"), "Embedded CLI module/version mismatch")
    deps = info.get("Deps") or []
    expected = {SDK: sdk_version, KEYRING: DEPENDENCIES[KEYRING][0], X_SYS: DEPENDENCIES[X_SYS][0]}
    if os_ == "windows":
        expected[WINCRED] = DEPENDENCIES[WINCRED][0]
    elif os_ == "linux":
        expected[DBUS] = DEPENDENCIES[DBUS][0]
    require(len(deps) == len(expected) and {d.get("Path"): d.get("Version") for d in deps} == expected
            and not any(d.get("Replace") for d in deps), "Embedded dependency mismatch")
    if cli_sum is not None:
        require(main.get("Sum") == cli_sum and next(d for d in deps if d["Path"] == SDK).get("Sum") == sdk_sum,
                "Embedded module checksum mismatch")
        require(dependency_sums is not None and all(
            d.get("Sum") == dependency_sums.get((d["Path"], d["Version"]))
            and bool(d.get("Sum")) for d in deps if d["Path"] != SDK), "Embedded dependency checksum mismatch")
    settings = {item["Key"]: item["Value"] for item in info["Settings"]}
    require(settings.get("GOOS") == os_ and settings.get("GOARCH") == arch
            and settings.get("CGO_ENABLED") == "0", "Incorrect binary target")


def build_archives(version, sdk_version, contract, files, directory, work, env, cli_sum=None, sdk_sum=None):
    sums = {}
    for line in files["go.sum"].decode().splitlines():
        path, pinned, checksum = line.split()
        sums[path, pinned] = checksum
    for os_, arch in TARGETS:
        target_env = {**env, "GOOS": os_, "GOARCH": arch}
        run("go", "install", "-trimpath", f"{MODULE}/cmd/tooley@{version}", cwd=work, env=target_env)
        name = "tooley.exe" if os_ == "windows" else "tooley"
        bin_dir = work / "gopath" / "bin"
        if (os_, arch) != ("linux", "amd64"):
            bin_dir = bin_dir / f"{os_}_{arch}"
        binary = bin_dir / name
        info = json.loads(output("go", "version", "-m", "-json", str(binary), cwd=work, env=env))
        verify_build_info(info, version, sdk_version, os_, arch, cli_sum, sdk_sum, sums)
        if (os_, arch) == ("linux", "amd64"):
            reported = json.loads(output(str(binary), "version", cwd=work, env=env))
            require(reported == {"version": version, "sdk_version": sdk_version, "api_contract": contract,
                                 "api_origin": "https://api.tooley.work", "verification_origin": "https://tooley.work"},
                    "Native CLI version report mismatch")
        staging = work / "archive"
        staging.mkdir()
        shutil.copyfile(binary, staging / name)
        (staging / name).chmod(0o755)
        for doc in ("LICENSE", "README.md"):
            (staging / doc).write_bytes(files[doc])
        destination = directory / archive_name(version, os_, arch)
        if os_ == "windows":
            with zipfile.ZipFile(destination, "w", zipfile.ZIP_DEFLATED) as archive:
                for item in (name, "LICENSE", "README.md"):
                    archive.write(staging / item, item)
        else:
            with tarfile.open(destination, "w:gz") as archive:
                for item in (name, "LICENSE", "README.md"):
                    archive.add(staging / item, arcname=item)
        shutil.rmtree(staging)


def build(version, ref, directory):
    commit, files, changes = source_files(version, ref)
    directory.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory(prefix="cli-release-") as tmp:
        work = Path(tmp)
        env = public_environment(work)
        data = download(MODULE, version, work, env)
        verify_module(data, files, version)
        manifest = json.loads(output("go", "mod", "edit", "-json", data["GoMod"], cwd=work, env=env))
        sdk_version = sdk_requirement(manifest)
        sdk = download(SDK, sdk_version, work, env)
        sdk_source = (Path(sdk["Dir"]) / "schema_generated.go").read_text()
        match = re.search(r'^const APIContractVersion = "([0-9]+\.[0-9]+\.[0-9]+)"$', sdk_source, re.M)
        require(match, "Cannot determine pinned SDK API contract")
        contract = match.group(1)
        build_archives(version, sdk_version, contract, files, directory, work, env, data["Sum"], sdk["Sum"])
        require(not (work / "go.mod").exists(), "Consumer unexpectedly became a module")
        (directory / "SHA256SUMS").write_text("".join(
            f"{digest(directory / name)}  {name}\n" for name in asset_names(version)[:-1]))
        (directory / "release-notes.md").write_text(
            f"## Install\n\n```sh\ngo install {MODULE}/cmd/tooley@{version}\n```\n\n"
            "Or download the archive for your platform below. Verify SHA-256 checksums and GitHub provenance before installation.\n\n"
            f"CLI: {version}\n\nGo SDK: {sdk_version}\n\nAPI contract: {contract}\n\nSource commit: `{commit}`\n\n"
            f"Go module checksum: `{data['Sum']}`\n\nGo mod checksum: `{data['GoModSum']}`\n\n"
            f"## Changes\n\n{changes}\n")
        verify_bundle(directory, version)
    print(f"Verified {version} and built all six target archives")


def gh(*args):
    return output("gh", *args).decode()


def verify_remote_tag(tag, commit):
    data = json.loads(gh("api", f"repos/{REPO}/git/ref/tags/{tag}"))
    require(data["ref"] == "refs/tags/" + tag and data["object"]["type"] == "tag",
            "Remote annotated tag missing")
    annotated = json.loads(gh("api", f"repos/{REPO}/git/tags/{data['object']['sha']}"))
    require(annotated["object"]["type"] == "commit" and annotated["object"]["sha"] == commit,
            "Remote tag no longer matches reviewed commit")


def find_release(tag):
    rows = gh("api", "--paginate", f"repos/{REPO}/releases?per_page=100",
              "--jq", '.[] | [.id, .tag_name, .draft] | @tsv')
    matches = [row.split("\t") for row in rows.splitlines() if row.split("\t")[1] == tag]
    require(len(matches) <= 1, "Multiple releases for tag")
    return matches[0] if matches else None


def verify_remote_assets(assets, paths):
    expected = {p.name: (p.stat().st_size, "sha256:" + digest(p)) for p in paths}
    require(len(assets) == len(expected) and {a["name"] for a in assets} == set(expected),
            "Remote draft asset set mismatch")
    for asset in assets:
        require(asset["state"] == "uploaded" and (asset["size"], asset.get("digest")) == expected[asset["name"]],
                "Remote draft asset digest or size mismatch")


def publish(version, ref, directory, commit):
    tag = release_tag(version)
    require(ref == "refs/tags/" + tag and OID.fullmatch(commit), "Invalid publication source")
    require(os.environ.get("GITHUB_REPOSITORY") == REPO and os.environ.get("GITHUB_EVENT_NAME") == "push"
            and os.environ.get("GITHUB_REF") == ref, "Publication requires an official tag push")
    paths = verify_bundle(directory, version)
    verify_remote_tag(tag, commit)
    # No create/upload/edit calls until every byte has verified provenance.
    require(git("rev-parse", "HEAD") == commit, "Publication checkout differs from attested source")
    for path in paths + [directory / "release-notes.md"]:
        run("gh", "attestation", "verify", str(path), "--repo", REPO,
            "--signer-workflow", WORKFLOW, "--source-ref", ref, "--source-digest", commit,
            "--deny-self-hosted-runners")
    require(find_release(tag) is None, "Release or draft already exists; inspect it manually")
    run("gh", "release", "create", tag, *map(str, paths), "--repo", REPO, "--verify-tag",
        "--draft", "--latest=false", "--title", "Tooley CLI " + version,
        "--notes-file", str(directory / "release-notes.md"))
    draft = find_release(tag)
    require(draft and draft[2] == "true", "Expected a draft release")
    assets = json.loads(gh("api", f"repos/{REPO}/releases/{draft[0]}/assets?per_page=100"))
    verify_remote_assets(assets, paths)
    verify_remote_tag(tag, commit)
    require(find_release(tag) == draft, "Draft release changed")
    run("gh", "release", "edit", tag, "--repo", REPO, "--draft=false", "--latest=false")
    print(f"Published verified CLI release {version}")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=("build", "verify", "publish"))
    parser.add_argument("--version", required=True)
    parser.add_argument("--ref", default=os.environ.get("GITHUB_REF", ""))
    parser.add_argument("--directory", type=Path, required=True)
    parser.add_argument("--commit", default="")
    args = parser.parse_args()
    directory = args.directory.resolve()
    if args.mode == "build":
        build(args.version, args.ref, directory)
    elif args.mode == "verify":
        verify_bundle(directory, args.version)
    else:
        publish(args.version, args.ref, directory, args.commit)


if __name__ == "__main__":
    main()
