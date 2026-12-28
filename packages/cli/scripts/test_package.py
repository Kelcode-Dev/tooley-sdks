"""Verify a synthetic tagged CLI module and go install from outside a module."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile

PACKAGE = Path(__file__).resolve().parents[1]
MODULE = "github.com/Kelcode-Dev/tooley-sdks/packages/cli"
SDK = "github.com/Kelcode-Dev/tooley-sdks/packages/go"
REMOTE = "https://github.com/Kelcode-Dev/tooley-sdks"
VERSION = "v0.0.0"
FILES = {
    ".gitignore", "CHANGELOG.md", "LICENSE", "README.md", "go.mod", "go.sum",
    "cmd/tooley/main.go", "cmd/tooley/main_test.go", "cmd/tooley/output.go",
    "scripts/test_package.py", "cmd/tooley/auth.go", "cmd/tooley/auth_test.go",
    "cmd/tooley/credential.go", "cmd/tooley/credential_file_unix.go",
    "cmd/tooley/credential_file_other.go", "cmd/tooley/credential_file_unix_test.go",
}


def run(*args, cwd, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env, text=True).strip()


def main():
    manifest = json.loads(run("go", "mod", "edit", "-json", cwd=PACKAGE))
    sdk_version = next(dep["Version"] for dep in manifest["Require"] if dep["Path"] == SDK)
    tracked = set(run("git", "ls-files", "--", ".", cwd=PACKAGE).splitlines())
    if tracked != FILES:
        raise SystemExit("Unexpected tracked CLI files: " + repr(sorted(tracked ^ FILES)))
    with tempfile.TemporaryDirectory(prefix="tooley-cli-package-") as tmp:
        root = Path(tmp)
        repo = root / "source"
        dest = repo / "packages/cli"
        dest.mkdir(parents=True)
        for path in FILES:
            target = dest / path
            target.parent.mkdir(parents=True, exist_ok=True)
            if (PACKAGE / path).is_symlink():
                raise SystemExit("Unexpected symlink in CLI module")
            shutil.copyfile(PACKAGE / path, target)
        local_sdk = "--local-sdk" in sys.argv
        if local_sdk:
            sdk_dir = PACKAGE.parent / "go"
            for path in run("git", "ls-files", "--", ".", cwd=sdk_dir).splitlines():
                target = repo / "packages/go" / path
                target.parent.mkdir(parents=True, exist_ok=True)
                if (sdk_dir / path).is_symlink():
                    raise SystemExit("Unexpected SDK symlink")
                shutil.copyfile(sdk_dir / path, target)
        git_env = {**os.environ, "GIT_CONFIG_NOSYSTEM": "1",
                   "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_COUNT": "0",
                   "GIT_TERMINAL_PROMPT": "0"}
        run("git", "init", "--quiet", "--object-format=sha256", cwd=repo, env=git_env)
        run("git", "add", ".", cwd=repo, env=git_env)
        run("git", "-c", "user.name=CLI package test", "-c", "user.email=test@example.invalid",
            "commit", "--no-gpg-sign", "--quiet", "-m", "Synthetic package", cwd=repo, env=git_env)
        run("git", "tag", "packages/cli/" + VERSION, cwd=repo, env=git_env)
        if local_sdk:
            run("git", "tag", "packages/go/" + sdk_version, cwd=repo, env=git_env)
        consumer = root / "consumer"
        consumer.mkdir()
        # Only the isolated synthetic CLI module is exempt from public checksums.
        # The published Go SDK dependency must use the public proxy and sumdb.
        env = {**git_env, "GOENV": "off", "GOTOOLCHAIN": "local",
               "GOPROXY": "https://proxy.golang.org", "GOSUMDB": "sum.golang.org",
               "GOPRIVATE": "", "GONOPROXY": MODULE, "GONOSUMDB": MODULE,
               "GOMODCACHE": str(root / "cache"), "GOWORK": "off", "GOFLAGS": "",
               "GOBIN": str(root / "bin"), "GIT_CONFIG_COUNT": "1",
               "GIT_CONFIG_KEY_0": f"url.{repo.as_uri()}.insteadOf", "GIT_CONFIG_VALUE_0": REMOTE,
               "GIT_ALLOW_PROTOCOL": "file"}
        if local_sdk:
            env["GONOPROXY"] = env["GONOSUMDB"] = MODULE + "," + SDK
        downloaded = json.loads(run("go", "mod", "download", "-json", MODULE + "@" + VERSION,
                                    cwd=consumer, env=env))
        prefix = MODULE + "@" + VERSION + "/"
        with zipfile.ZipFile(downloaded["Zip"]) as archive:
            expected = {prefix + path for path in FILES}
            actual = set(archive.namelist())
            if actual != expected:
                raise SystemExit("Unexpected CLI module archive: " + repr(sorted(actual ^ expected)))
            for path in FILES:
                if archive.read(prefix + path) != (PACKAGE / path).read_bytes():
                    raise SystemExit("CLI module archive content mismatch")
        run("go", "install", MODULE + "/cmd/tooley@" + VERSION, cwd=consumer, env=env)
        binary = root / "bin" / ("tooley.exe" if os.name == "nt" else "tooley")
        result = json.loads(run(str(binary), "version", cwd=consumer, env=env))
        if result["version"] != VERSION:
            raise SystemExit("Unexpected installed CLI version")
        if result["sdk_version"] != sdk_version:
            raise SystemExit("Unexpected linked SDK version")
        if "tooley tools run" not in run(str(binary), "help", cwd=consumer, env=env):
            raise SystemExit("Installed CLI help is invalid")
        if (consumer / "go.mod").exists():
            raise SystemExit("Consumer was unexpectedly turned into a Go module")
        print("Tagged CLI archive, SDK dependency and standalone go install passed")
        if "--release-archives" in sys.argv:
            # Exercise the production archive builder against the isolated tagged
            # fixture, not a real release or a production wallet.
            sys.path.insert(0, str(PACKAGE.parents[1] / "scripts"))
            from cli_release import build_archives
            sdk = json.loads(run("go", "mod", "download", "-json", SDK + "@" + sdk_version,
                                 cwd=consumer, env=env))
            archive_env = {**env, "GOPATH": str(consumer / "gopath"), "CGO_ENABLED": "0"}
            archive_env.pop("GOBIN", None)
            directory = root / "archives"
            directory.mkdir()
            build_archives(VERSION, sdk_version, result["api_contract"],
                           {path: (PACKAGE / path).read_bytes() for path in FILES},
                           directory, consumer, archive_env, downloaded["Sum"], sdk["Sum"])
            print("All six standalone archive targets verified")


if __name__ == "__main__":
    main()
