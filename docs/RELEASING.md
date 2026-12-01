# Releasing SDKs

Each language package is versioned independently. JavaScript releases use `js/v<version>` tags matching `packages/js/package.json`.

Before releasing, review the changelog, ensure the contract snapshot is current, run CI and complete the [opt-in live integration tests](../packages/js/integration/README.md) against a compatible API. Do not use customer wallets or put live API credentials in public CI.

Releases are staged to npm and require maintainer approval with 2FA. The first version is staged manually; subsequent versions use the tag-triggered GitHub Actions workflow with npm Trusted Publishing (stage-only). The workflow requires npm 11.15.0 or later. A release tag alone does not publish the package.

See npm's [staged publishing](https://docs.npmjs.com/staged-publishing/) and [Trusted Publishing](https://docs.npmjs.com/trusted-publishers/) documentation. Repository and registry access controls are maintained by the project maintainers.
