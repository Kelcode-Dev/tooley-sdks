# Contributing

Keep changes scoped to the relevant SDK and use its package-local commands. Add tests for behaviour changes, especially retries, authentication and file transfer. Never commit credentials, customer data or generated distribution artefacts. Submit a pull request with the motivation, tests and compatibility implications.

## Dev Container (recommended)

Install Docker and the [VS Code Dev Containers extension](https://marketplace.visualstudio.com/items?itemName=ms-vscode-remote.remote-containers). Open the repository and select **Dev Containers: Reopen in Container** from the command palette. On WSL, keep the checkout in the Linux filesystem.

The container provides Debian 13, Node.js 24, Python 3.13, PHP 8.6 with the development extensions, Composer 2.11.3, Go 1.27, Git, GitHub CLI and OpenSSL. Dependency installation runs as a non-root user after creation. The Python environment is kept under the container user's home; the JavaScript and PHP dependencies remain package-local. Rebuild after changes to the Dockerfile, or rerun `bash .devcontainer/post-create.sh` to refresh dependencies. Run `bash .devcontainer/check.sh` for the local contract, unit and consumer checks.

Runtime image tags pin version lines (Composer pins its release), not immutable digests; Debian packages and Python dependency resolution can also change on rebuild. CI remains authoritative for the full supported runtime matrix. No privileged mode, Docker socket, publishing credentials or production wallet secrets are configured. VS Code may forward Git credentials and the SSH agent from the host by default; only open trusted checkouts, and do not run untrusted changes with forwarded credentials. The container shares the working tree with the host, so installed dependencies and generated files can persist there. Home-directory caches are retained until the container is removed or rebuilt; no shared named cache volumes are configured.

The optional Dev Container CI workflow builds the image and exercises the bootstrap and non-production checks without production credentials (package installation and isolated Python builds may contact public dependency registries). It is not a required branch-protection check because it uses path filters.

## Path-aware SDK CI

All four SDK workflows and the CLI workflow start on every pull request and push to main. A shared, read-only routing job compares the complete checked-out Git tree with the event's base revision; the stable required checks always evaluate the routing result and the expected test/packaging outcomes.

- Changes confined to a known SDK directory run that SDK's full matrix and packaging checks, including package-local documentation
- Root README, CONTRIBUTING and SECURITY Markdown files, and Markdown under docs, need no SDK runtime jobs when changed on their own
- Shared contract, workflow, Dev Container, shared script, licence and unknown paths run all SDK suites
- Changes spanning multiple SDK directories select all affected SDKs; deletions and renames are included
- Missing or unreliable comparison revisions, empty diffs and unsupported events conservatively run the full applicable suite

A failed router, invalid output, unexpected skipped job or failed required test cannot pass the aggregate check. The four existing check names remain unchanged; the CLI has its own `cli-ci-required` check. Manual dispatch runs the full selected language workflow, as do applicable release-tag events. Release publication, reconciliation, production integration and optional Dev Container workflows retain their existing triggers and checks.

Run `python3 scripts/test_ci_scope.py` from the repository root to test the routing policy, including SHA-1 and SHA-256 Git fixtures. These regression checks also run in the routing jobs. No third-party path-filter action is required.

## JavaScript / TypeScript

Node.js 22 or later. From `packages/js`:

```sh
npm ci --ignore-scripts
npm audit --audit-level=high
npm test
npm run test:package
```

The tests check contract consistency, compilation and unit behaviour. Package tests verify the published file allowlist and ESM, CommonJS and TypeScript consumer compatibility.

## Python

Python 3.11 or later. From `packages/python`, create and activate a local virtual environment:

```sh
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -e .
python scripts/generate_types.py --check
python -m unittest discover -s tests -v
python -m pip check
```

For packaging changes, also run the checks used by Python CI:

```sh
python -m pip install build==1.6.1 twine==7.0.0 pip-audit==2.10.1
python -m pip_audit --local --skip-editable
python -m build
python -m twine check --strict dist/*
python scripts/test_package.py
```

Cover both synchronous and asynchronous client behaviour when changing shared functionality. Package tests verify wheel and source distribution contents and exercise an installed wheel.

## PHP

64-bit PHP 8.3 or later, with cURL and JSON extensions, plus Composer and PHPUnit's development extensions. From `packages/php`:

```sh
composer install --no-plugins --no-scripts
composer validate --strict
composer check-platform-reqs
composer audit
composer test
bash scripts/test-transport.sh
composer test:package
```

Run the loopback HTTPS transport test when changing request construction or connection security. Package tests verify an archive allowlist and a clean Composer consumer installation. Commit the development lockfile generated for the minimum PHP platform; do not include it in the distribution archive.

## Go

Go 1.26 or later; use the latest security patch of a supported release. From `packages/go`:

```sh
python3 scripts/generate_types.py --check
go vet ./...
go test -race -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
python3 scripts/test_package.py
```

Stage the new module files before the packaging check. The test downloads a tagged module from an isolated local SHA-256 Git repository, compares the archive allowlist and contents, and runs a clean consumer. It does not contact the public Go registry. CI scans reachable vulnerabilities with a pinned Go-team tool, without adding runtime dependencies.

## CLI

Go 1.26 or later. From `packages/cli`:

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -race -count=1 ./...
python3 scripts/test_package.py
```

The CLI is an independent module with a pinned published SDK dependency. Stage package files before running the synthetic tagged installation test. No production credits or credentials are needed. See its [README](packages/cli/README.md).

## Shared API contract

Update `contracts/openapi.json` only from a verified commercial API release. Regenerate all SDKs' schema types from the shared snapshot:

- JavaScript: `npm run generate` from `packages/js`
- Python: `python scripts/generate_types.py` from `packages/python`
- PHP: `composer generate` from `packages/php`
- Go: `python3 scripts/generate_types.py` from `packages/go`

Do not edit generated schema types manually. Run the checks for all SDKs when changing the shared contract. Discover tool-specific parameters and pricing at runtime rather than hardcoding the catalogue.

## Live integration and releases

Live integration tests are opt-in and use dedicated test wallets. Never use customer wallets, expose credentials in logs or run overlapping tests against the same wallets.

See the [JavaScript integration guide](packages/js/integration/README.md), [Python integration guide](packages/python/integration/README.md), [PHP integration guide](packages/php/integration/README.md) and [Go integration guide](packages/go/integration/README.md) for configuration and execution.

Maintainers follow the [release guide](docs/RELEASING.md). Each SDK is versioned and released independently. Follow the [SDK onboarding checklist](docs/SDK-ONBOARDING.md) when introducing a language.
