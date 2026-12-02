# Contributing

Keep changes scoped to the relevant SDK and use its package-local commands. Add tests for behaviour changes, especially retries, authentication and file transfer. Never commit credentials, customer data or generated distribution artefacts. Submit a pull request with the motivation, tests and compatibility implications.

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

## Shared API contract

Update `contracts/openapi.json` only from a verified commercial API release. Regenerate all SDKs' schema types from the shared snapshot:

- JavaScript: `npm run generate` from `packages/js`
- Python: `python scripts/generate_types.py` from `packages/python`
- PHP: `composer generate` from `packages/php`

Do not edit generated schema types manually. Run the checks for all SDKs when changing the shared contract. Discover tool-specific parameters and pricing at runtime rather than hardcoding the catalogue.

## Live integration and releases

Live integration tests are opt-in and use dedicated test wallets. Never use customer wallets, expose credentials in logs or run overlapping tests against the same wallets.

See the [JavaScript integration guide](packages/js/integration/README.md), [Python integration guide](packages/python/integration/README.md) and [PHP integration guide](packages/php/integration/README.md) for configuration and execution.

Maintainers follow the [release guide](docs/RELEASING.md). Each SDK is versioned and released independently. Follow the [SDK onboarding checklist](docs/SDK-ONBOARDING.md) when introducing a language.
