"""Test a real tagged module download and consumer against a synthetic local Git remote."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile

PACKAGE = Path(__file__).resolve().parents[1]
MODULE = 'github.com/Kelcode-Dev/tooley-sdks/packages/go'
REMOTE = 'https://github.com/Kelcode-Dev/tooley-sdks'
VERSION = 'v0.0.0'
FILES = {
    'go.mod', 'LICENSE', 'README.md', 'CHANGELOG.md', 'client.go', 'multipart.go',
    'schema_generated.go', 'client_test.go', 'device.go', 'device_test.go', 'integration/main.go',
    'integration/README.md', 'scripts/generate_types.py', 'scripts/test_package.py',
}


def run(*args, cwd, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env, text=True).strip()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--object-format', choices=['sha1', 'sha256'], default='sha256')
    args = parser.parse_args()
    tracked = set(run('git', 'ls-files', '--', '.', cwd=PACKAGE).splitlines())
    if tracked != FILES:
        raise SystemExit('Unexpected tracked Go module files: ' + repr(sorted(tracked ^ FILES)))
    with tempfile.TemporaryDirectory(prefix='tooley-go-package-') as tmp:
        root = Path(tmp)
        repo = root / 'source'
        repo.mkdir()
        dest = repo / 'packages/go'
        dest.mkdir(parents=True)
        for path in FILES:
            target = dest / path
            target.parent.mkdir(parents=True, exist_ok=True)
            if (PACKAGE / path).is_symlink():
                raise SystemExit('Unexpected symlink in module')
            shutil.copyfile(PACKAGE / path, target)
        git_env = {**os.environ, 'GIT_CONFIG_NOSYSTEM': '1', 'GIT_CONFIG_GLOBAL': os.devnull,
                   'GIT_CONFIG_COUNT': '0', 'GIT_TERMINAL_PROMPT': '0'}
        run('git', 'init', '--quiet', f'--object-format={args.object_format}', cwd=repo, env=git_env)
        run('git', 'add', '.', cwd=repo, env=git_env)
        run('git', '-c', 'user.name=SDK package test', '-c', 'user.email=test@example.invalid',
            'commit', '--quiet', '-m', 'Synthetic package', cwd=repo, env=git_env)
        run('git', 'tag', 'packages/go/' + VERSION, cwd=repo, env=git_env)
        consumer = root / 'consumer'
        consumer.mkdir()
        go_version = next(line for line in (PACKAGE / 'go.mod').read_text().splitlines() if line.startswith('go '))
        (consumer / 'go.mod').write_text(f'module test.invalid/consumer\n\n{go_version}\n\nrequire {MODULE} {VERSION}\n')
        (consumer / 'main.go').write_text('package main\nimport tooley "' + MODULE + '"\nfunc main() { if _, err := tooley.NewClient(tooley.Config{}); err != nil { panic(err) } }\n')
        # Bypass public checksum lookup ONLY for this isolated, unpublished fixture.
        env = {**git_env, 'GOENV': 'off', 'GOTOOLCHAIN': 'local', 'GOPROXY': 'direct',
               'GOPRIVATE': '', 'GONOPROXY': '', 'GONOSUMDB': MODULE, 'GOMODCACHE': str(root / 'cache'),
               'GOWORK': 'off', 'GOFLAGS': '', 'GIT_CONFIG_COUNT': '1',
               'GIT_CONFIG_KEY_0': f'url.{repo.as_uri()}.insteadOf', 'GIT_CONFIG_VALUE_0': REMOTE,
               'GIT_ALLOW_PROTOCOL': 'file'}
        downloaded = json.loads(run('go', 'mod', 'download', '-json', MODULE + '@' + VERSION, cwd=consumer, env=env))
        prefix = MODULE + '@' + VERSION + '/'
        with zipfile.ZipFile(downloaded['Zip']) as archive:
            actual = set(archive.namelist())
            expected = {prefix + path for path in FILES}
            if actual != expected:
                raise SystemExit('Unexpected module archive contents: ' + repr(sorted(actual ^ expected)))
            for path in FILES:
                if archive.read(prefix + path) != (PACKAGE / path).read_bytes():
                    raise SystemExit('Module archive content mismatch')
        run('go', 'run', '-mod=readonly', '.', cwd=consumer, env=env)
        print(f'{args.object_format} tagged module download, archive allowlist, exact bytes and clean consumer passed')


if __name__ == '__main__':
    main()
