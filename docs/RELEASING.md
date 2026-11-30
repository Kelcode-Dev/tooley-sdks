# JavaScript SDK release procedure

## Before first publication

1. Confirm the API origin discrepancy and run live smoke tests with a dedicated test wallet against the production API or a controlled environment. Do not use a real customer's wallet.
2. Confirm `@kelcode/tooley` is available within the npm organisation and approve the Apache 2.0 licence.
3. Use GitHub-hosted runners for this public repository; remove access to Homeops. Protect `main` and the `js/v*` tag namespace against untrusted writers. Configure the `npm-production` environment to allow only approved release tags, with required reviewers where available.
4. Install a supported Node.js LTS and current npm CLI (11.5.1 minimum for OIDC; a newer version supporting `npm stage publish` is required for staging). In `packages/js`, run `npm ci`, `npm audit --audit-level=high`, `npm test` and `npm pack --dry-run`. Verify the tarball contents.
5. Authenticate locally using `npm login` and `npm whoami`. Publish the first approved version with `npm publish --access public` and interactive 2FA. Do not push its release tag yet, since the package's trusted publisher is not set up and the version will already exist after manual publication.
6. On the new npm package settings, configure Trusted Publishing for GitHub Actions: owner `Kelcode-Dev`, repo `tooley-sdks`, workflow `js-release.yaml`, environment `npm-production`, allow stage publishing only. Restrict conventional tokens once verified; do not store an npm access token in GitHub. See https://docs.npmjs.com/trusted-publishers/ and https://docs.npmjs.com/cli/v11/commands/npm-stage/.

## Later releases

Update package and lockfile versions together (for example `npm version patch --no-git-tag-version` within `packages/js`). Review and commit the change; ensure the version has not already been published. Push a protected `js/v<version>` tag matching package.json only after reviewing CI. The workflow tests and stages publication on GitHub-hosted infrastructure using OIDC. Inspect the staged package on npm and approve it with 2FA. A tag alone does not make the package public.

The workflow is prepared but has not been executed here. Review npm CLI staging support and environment protection in the actual GitHub runner before the first automated release. Do not use a production API key in public CI. Contract and HTTP tests are offline; live smoke tests are an explicit separate gate.
