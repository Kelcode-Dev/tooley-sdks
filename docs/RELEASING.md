# Releasing SDKs

Each language package is versioned independently. JavaScript releases use `js/v<version>` tags matching `packages/js/package.json`.

Before releasing, review the changelog, ensure the contract snapshot is current, run CI and complete the [opt-in live integration tests](../packages/js/integration/README.md) against a compatible API. Use only dedicated test wallets; never expose live API credentials in public CI logs or untrusted workflows.

Releases are staged to npm and require maintainer approval with 2FA. The first version was staged manually; subsequent versions use the tag-triggered GitHub Actions workflow with npm Trusted Publishing (stage-only). The workflow requires npm 11.15.0 or later. A release tag alone does not publish the package.

See npm's [staged publishing](https://docs.npmjs.com/staged-publishing/) and [Trusted Publishing](https://docs.npmjs.com/trusted-publishers/) documentation. Repository and registry access controls are maintained by the project maintainers.

## JavaScript release baseline

`@kelcode/tooley@0.1.0` was published on 2 December 2026. The published source baseline is `9ac39473b03db51cf4847d82b1208cc97b732368c175f0edeb599b05542f8fde` (the release preparation revision); the published tarball SHA-1 is `fbf216fadc716eda39096b814295bfa07fbc441a`. The release tag `js/v0.1.0` must point to that baseline, not subsequent documentation changes. The current staging workflow excludes this tag. Because the historical revision does not contain that exclusion, temporarily disable the staging workflow before pushing the initial tag, verify the tag, and re-enable the workflow afterwards.

For subsequent releases, configure npm Trusted Publishing for `Kelcode-Dev/tooley-sdks`, workflow `js-release.yaml`, environment `npm-production`, with stage-only permission. Restrict the GitHub environment to authorised JavaScript release tags and protect those tags from unauthorised creation or changes. Do not configure a persistent npm publishing token. Review the staged version and approve it with 2FA; verify the registry version and install the published package in a clean consumer project.

## GitHub Releases

After npm publication, [Announce published JavaScript releases](../.github/workflows/js-github-release.yaml) reconciles existing stable `js/vX.Y.Z` tags with the public npm registry. Run it manually on `main` after approval for immediate release notes; leave the optional version blank to backfill all published JavaScript versions. It also runs daily at 08:17 UTC (subject to GitHub scheduling and inactivity limits).

The workflow requires a published version with matching package and repository metadata and an existing annotated tag on the main history with matching package version. It reads the version-specific changelog from that tag, adds the install command, npm link, Node.js requirement, API contract version and registry checksum. It never stages or publishes to npm, executes tagged code, creates or moves tags, overwrites existing releases/drafts, or uploads duplicate package artefacts. A missing public version is skipped during reconciliation; an explicitly requested unpublished version fails the run. GitHub Releases are not explicitly marked repository-wide latest, because SDK versions are independent. The workflow uses the repository-scoped GitHub token with contents write access; it needs no npm credentials or additional secrets. Tag signing and protection remain maintainer responsibilities.

## Python releases

Python releases use signed annotated tags `python/vX.Y.Z` matching `packages/python/pyproject.toml`. Verify Python CI and the [production integration tests](../packages/python/integration/README.md) before tagging a main-branch release revision. The [Publish Python release](../.github/workflows/python-release.yaml) workflow rebuilds and checks the wheel and source distribution, runs the contract and unit checks, dependency audit and installed-wheel tests, then uploads the validated distributions as a short-lived Actions artefact. The separate publishing job downloads those distributions and uses PyPI Trusted Publishing; it does not build code or use persistent PyPI secrets.

Configure the PyPI pending or existing Trusted Publisher for `kelcode-tooley`, owner `Kelcode-Dev`, repository `tooley-sdks`, workflow `python-release.yaml`, environment `pypi-production`. Before pushing a release tag, configure that GitHub environment with required reviewers and deployment tag rule `python/v*` only. Allow self-review only when necessary for a sole maintainer. Protect release tags and verify their signatures locally. PyPI publication is direct, not staged: review and approve the GitHub environment deployment only after inspecting the successful build. Do not retry a partial upload blindly; inspect the published files first.

[Announce published Python releases](../.github/workflows/python-github-release.yaml) runs after a successful publishing workflow, manually on main, or daily at 08:23 UTC. It independently checks the public PyPI version, package/repository identity, wheel and source distribution metadata (including non-yanked status), annotated tag on main and tagged package version. It creates release notes from the tagged changelog, including installation, runtime and API contract versions and distribution SHA-256 checksums. Existing releases and drafts are left unchanged. If public metadata is delayed, run it manually once the package is visible. It never uploads to PyPI or changes tags and has no PyPI credentials. Verify the published wheel in a clean consumer environment after approval.
