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

## PHP releases

PHP uses the Composer package `kelcode/tooley` and a public release-only distribution repository, `Kelcode-Dev/tooley-php`. Development and review remain in this monorepo. Public Packagist derives versions from root-level Composer manifests and Git tags, so the mirror receives `vX.Y.Z` while the authoritative monorepo uses `php/vX.Y.Z`. Do not add a version field to the Composer manifest.

### One-time setup

1. Create the public mirror repository with an initial README commit on `main`. Do not add a separate licence or package manifest manually; the workflow copies those from the monorepo. Disable Actions, issues and other unused features in the mirror; do not archive it.
2. Create an organisation-owned private GitHub App for the PHP mirror. Disable its webhook, grant repository Contents read/write and the implicit Metadata read permission only, and install it on **only** `tooley-php`. Generate a private key and keep it secure.
3. Create the `php-production` environment in the monorepo, with required reviewer approval, deployment tag pattern `php/v*` only and no branch deployments. A sole maintainer may need self-review enabled. Set environment variable `PHP_MIRROR_APP_CLIENT_ID` to the App client ID and environment secret `PHP_MIRROR_APP_PRIVATE_KEY` to the PEM private key. Do not put these values in the repository or PRs. Rotate the key periodically and revoke it if exposed. The installation token is short-lived; the private key is not.
4. Configure separate mirror rulesets: restrict main updates to the App and release tag creation (`v*`) to the App, using Always allow bypass for those restrictions only. Separately prohibit main deletion/force pushes and tag updates/deletions without bypass. Do not require PRs, signed commits or mandatory monorepo checks in the mirror; its unsigned automation commits/tags are derived from the signed source release. The source monorepo retains its existing protected PR and immutable tag rules.

### Prepare and publish

Verify the public package name and vendor ownership before publishing. Finalise the first changelog heading as exactly `## X.Y.Z`. Verify required CI, the PHP release dry run and the [production integration suite](../packages/php/integration/README.md) against the release revision. Create and locally verify a signed annotated `php/vX.Y.Z` tag on the reviewed main history, then push that tag. The workflow checks annotation, version and ancestry; it does not independently verify the GPG signature.

[Publish PHP distribution](../.github/workflows/php-release.yaml) builds and validates the package at PHP 8.3, exports the exact tracked release files (composer.json, README, changelog, licence and src PHP files), transfers the bundle using SHA-256 checked GitHub artefacts and dry-runs the mirror operation against a temporary local Git repository. PR runs never access publishing credentials. The publishing job repeats exact-source verification before minting the repository-scoped App token. Approve the environment only after the build and dry run succeed.

The mirror commit and annotated version tag record the source commit. Main and the new tag are pushed atomically, without force. An existing version is accepted only if its tree and source marker match exactly and the tag remains on main. Conflicting or out-of-order versions fail; never move a published tag. Release one version at a time. The mirror is a generated release distribution, not a subtree history or a place to edit the SDK. It intentionally omits tests, lockfiles, integration scripts and CI. Development commands in the package README refer to the monorepo.

After the first successful mirror push, submit its public URL, `https://github.com/Kelcode-Dev/tooley-php`, to [Packagist](https://packagist.org/packages/submit). Connect the maintainer's GitHub account and configure native Packagist synchronisation for the mirror, or configure its documented push webhook. Confirm the package is automatically synced. No Packagist API token is used by GitHub Actions. If indexing is delayed, use the package page's manual update rather than re-pushing the tag. Packagist also exposes dev-main; recommend stable releases to consumers.

### Verify and announce

[Announce published PHP releases](../.github/workflows/php-github-release.yaml) runs after a successful tag-triggered publish workflow, manually from main or daily at 08:31 UTC. It checks the public Packagist JSON version, source and distribution references, requirements, source/mirror tag ancestry and exact exported file contents. It creates a monorepo GitHub Release only after those checks succeed; existing releases and drafts remain untouched. No mirror credentials are needed. If the first package has not yet been registered or the index is delayed, rerun the announcement manually after the stable version is visible. A specifically requested missing version fails.

Verify a clean installation with `composer require kelcode/tooley:X.Y.Z --no-plugins --no-scripts` and public catalogue discovery before updating the SDK table and product documentation. If the push succeeded but indexing or reconciliation failed, inspect the existing tag and package metadata; do not force-push or blindly retry a publication. For a defective published release, use a new patch version and communicate the issue. Remove the App installation or revoke its private key to stop future mirror writes.

The publication path is intentionally different from npm and PyPI: a protected App credential authorises an immutable Git mirror release, and Packagist indexes that repository. The registry does not provide the same staged-publication or OIDC mechanism for public packages.

## Go releases

Go uses the module `github.com/Kelcode-Dev/tooley-sdks/packages/go`, with Go 1.26 or later and no third-party runtime dependencies. Stable module versions use signed annotated tags `packages/go/vX.Y.Z` (the module directory prefix is mandatory). This procedure supports v0 and v1; a future v2+ requires a deliberate semantic-import-versioning migration. See [Go module publishing](https://go.dev/doc/modules/publishing) and [multi-module source layout](https://go.dev/doc/modules/managing-source).

The tag push is publication, not staging. There is no registry account, publication credential, distribution mirror or production environment. Restrict creation of `packages/go/v*` tags to authorised maintainers and separately prohibit updates and deletions without bypass. Verify signatures locally; the workflow checks annotation, version and main ancestry but does not independently validate GPG signatures.

### Before pushing a tag

1. Finalise the first Go changelog heading as exactly `## X.Y.Z`, review and merge the release preparation PR, and verify all required checks on the release commit.
2. Run the [Go production integration](../packages/go/integration/README.md) on the intended main revision; use dedicated wallets and the shared integration concurrency group.
3. Run [Go CI](../.github/workflows/go-ci.yaml) manually on main with `release_version` set to the intended version including its `v` prefix. This exercises Go 1.26 and 1.27, generated types, formatting, dependency checks, vet, race tests, govulncheck, synthetic tagged SHA-256 module consumption and finalised release metadata. Do not tag if any check fails.
4. Pull the reviewed revision, ensure it is the tested main commit, create a signed annotated tag and verify the signature before pushing. Example for the initial release:

~~~sh
git switch main
git pull --ff-only
git tag -s packages/go/v0.1.0 -m "Go SDK v0.1.0"
git tag -v packages/go/v0.1.0
git push origin refs/tags/packages/go/v0.1.0
~~~

### After publication

The tag-triggered Go CI repeats the runtime matrix and, in a separate read-only job, downloads the exact version through `https://proxy.golang.org` using a fresh module cache and the public `sum.golang.org` checksum database. It disables direct Git fallback, private-module exceptions and checksum bypass, compares the full module ZIP and go.mod against tracked tagged source, and exercises a clean installed-module consumer at Go 1.26. Local SHA-256 Git support does not establish compatibility with the public proxy; the first release must prove that separately.

[Announce published Go releases](../.github/workflows/go-github-release.yaml) runs after successful tagged Go CI, manually on main or daily at 08:37 UTC. It independently requires a successful tag-specific Go CI run, an annotated tag on main, matching module identity and changelog, authenticated module and go.mod checksums, and exact public archive contents. It runs only the trusted main reconciliation script and does not execute downloaded or tagged SDK code. It creates a GitHub Release with installation instructions, contract/runtime versions and authenticated Go checksums. Existing releases and drafts are left unchanged; no tags are created or moved, no duplicate archives uploaded. The repository token has Actions read and Contents write permissions; there are no additional credentials. If the proxy is temporarily unavailable, rerun the failed tagged CI job and then reconcile manually with the version including its v prefix.

If the public proxy rejects SHA-256 repository retrieval or the downloaded bytes differ, stop and investigate. Never move an existing tag or disable checksum verification to force acceptance. Any distribution-layout change requires a separately reviewed decision. A defective published version requires a new version rather than retagging.

Finally verify a clean public consumer installation and live public catalogue discovery before updating the root SDK table, organisation profile and product documentation. Do not claim publication acceptance until the public proxy and checksum database checks pass.

## CLI releases

The independent CLI module is `github.com/Kelcode-Dev/tooley-sdks/packages/cli`; release tags are signed annotated `packages/cli/vX.Y.Z` tags (v0 or v1). It depends on an immutable, checksum-verified release of the Go SDK, not a local replacement.

Before publication, protect CLI tag creation and prevent tag updates/deletions, register the stable `cli-ci-required` branch check after it reports successfully, and prepare the package README for the intended version and finalise the first CLI changelog heading as exactly `## X.Y.Z`. Review and merge the release preparation PR and verify all checks. Run CLI CI manually on the intended main revision and verify the required CLI checks. Exercise public catalogue discovery and an explicit paid job with a dedicated test wallet before release; never use customer credentials or automatically retry an ambiguous submission.

Create and verify a signed annotated tag on that tested main commit. Pushing it publishes the Go module; there is no registry credential or staging mechanism. Do not move a published tag.

The tag-triggered CLI CI verifies tag shape, annotation, main ancestry and changelog version, downloads the exact tag and validates its module archive against tracked source through the public Go proxy and checksum database. It installs that exact public module from outside a module for Linux, macOS and Windows (amd64 and arm64), checks embedded CLI/SDK versions and target metadata, and executes the native binary's version command. It packages the binaries with the licence and README, calculates SHA-256 checksums and attests the archives, checksum manifest and release notes using GitHub's keyless build provenance. The build job cannot write repository contents.

A separate tag-only publication job downloads the immutable workflow artefact by ID, verifies every checksum and attestation against the repository, workflow, tag and source commit, and verifies the existing remote annotated tag. It creates a draft GitHub Release, checks uploaded asset names, sizes and SHA-256 digests, rechecks the tag and publishes the completed draft without marking it repository-wide latest. It uses only the repository-scoped GitHub token, cannot create attestations and never creates or moves tags. Existing releases and drafts are not overwritten. If a run fails after draft creation, inspect the draft and verified artefact manually before proceeding; do not blindly retry or move the tag. Verify the signature locally before pushing and use a new version for any changed bytes.

Only advertise the versioned `go install` command and binaries as publicly available after the exact release has been verified. See the [CLI README](../packages/cli/README.md) for the versioned installation and provenance verification commands.
