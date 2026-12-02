# Releasing SDKs

Each language package is versioned independently. JavaScript releases use `js/v<version>` tags matching `packages/js/package.json`.

Before releasing, review the changelog, ensure the contract snapshot is current, run CI and complete the [opt-in live integration tests](../packages/js/integration/README.md) against a compatible API. Use only dedicated test wallets; never expose live API credentials in public CI logs or untrusted workflows.

Releases are staged to npm and require maintainer approval with 2FA. The first version was staged manually; subsequent versions use the tag-triggered GitHub Actions workflow with npm Trusted Publishing (stage-only). The workflow requires npm 11.15.0 or later. A release tag alone does not publish the package.

See npm's [staged publishing](https://docs.npmjs.com/staged-publishing/) and [Trusted Publishing](https://docs.npmjs.com/trusted-publishers/) documentation. Repository and registry access controls are maintained by the project maintainers.

## JavaScript release baseline

`@kelcode/tooley@0.1.0` was published on 2 December 2026. The published source baseline is `9ac39473b03db51cf4847d82b1208cc97b732368c175f0edeb599b05542f8fde` (the release preparation revision); the published tarball SHA-1 is `fbf216fadc716eda39096b814295bfa07fbc441a`. The release tag `js/v0.1.0` must point to that baseline, not subsequent documentation changes. The current staging workflow excludes this tag. Because the historical revision does not contain that exclusion, temporarily disable the staging workflow before pushing the initial tag, verify the tag, and re-enable the workflow afterwards.

For subsequent releases, configure npm Trusted Publishing for `Kelcode-Dev/tooley-sdks`, workflow `js-release.yaml`, environment `npm-production`, with stage-only permission. Restrict the GitHub environment to authorised JavaScript release tags and protect those tags from unauthorised creation or changes. Do not configure a persistent npm publishing token. Review the staged version and approve it with 2FA; verify the registry version and install the published package in a clean consumer project.
