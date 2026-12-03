# Onboarding an SDK

Use the existing SDKs as behavioural reference implementations, not as a requirement to reproduce their language-specific internals. A new SDK lives under `packages/<language>` and shares the authoritative `contracts/openapi.json` snapshot. Keep the implementation and registry release work as separate stages.

## Stage 1: implementation and acceptance

- [ ] Agree package identity, language namespace, supported runtime versions, licence, dependencies and distribution layout. Do not claim an unverified registry name is reserved.
- [ ] Use the same contract snapshot as the existing SDKs. Generate idiomatic wire types deterministically, check regeneration in CI and fail on unsupported schema changes. Never hardcode the processor catalogue or tariffs.
- [ ] Implement every commercial API operation, including public catalogue and credit packs, authenticated jobs and wallet, checkout status and one-time redemption. Match JSON and multipart envelopes, repeated file parts, status semantics and output indexing.
- [ ] Verify HTTPS origin handling, TLS validation, redirect and environment-proxy policy, authentication boundaries, safe errors and caller-owned secrets. Do not introduce credential persistence, telemetry or unexpected local writes. Document any temporary storage behaviour explicitly.
- [ ] Never retry chargeable submissions or redemption automatically. Preserve caller-controlled idempotency keys on ambiguous submission errors, poll against a bounded deadline, honour HTTP 429 Retry-After, return terminal failure/cancellation and retain known job identifiers for recovery. Local timeout must not cancel remote jobs.
- [ ] Document language-specific upload, download and resource lifecycle behaviour. Avoid unbounded in-memory file transfers; make final output destinations caller-controlled.
- [ ] Add offline unit checks covering routes, auth, exact envelopes, error handling, idempotency, polling, downloads and input validation. Where possible, test the real transport against a local fixture in addition to mocks.
- [ ] Build an installable distribution, check its file allowlist and metadata, and exercise it from a clean consumer environment. Validate runtime requirements and audit dependencies. Use reproducible development dependency resolution when the ecosystem supports it.
- [ ] Add an unconditional PR workflow with a stable `<language>-ci-required` aggregate check. Extend the shared SDK change-detection policy and tests for the new language. Test supported runtimes on hosted runners; the aggregate must require successful routing and only accept intentionally skipped jobs when routing proves the SDK is unaffected. It must fail for unexpected upstream failure or skip. Pin third-party actions to reviewed commit SHAs. Register the mandatory check in branch protection only after it reports a successful result.
- [ ] Update the shared Dev Container toolchain and bootstrap/smoke checks when introducing a new runtime or build dependency.
- [ ] Add the package ecosystem to Dependabot. Treat build-tool and release-action upgrades as dependency changes requiring relevant regression tests.
- [ ] Add an opt-in, main-only live integration workflow using existing dedicated test wallets and the shared `tooley-production-integration` concurrency group. Verify catalogue, auth, positive JSON and file jobs, exact ledger settlement/release, validation, idempotency conflict, insufficient credits, wallet isolation and cancellation. Keep checkout/redemption offline; document expiry and asynchronous coverage where applicable.
- [ ] Keep live wallet secrets, job IDs, idempotency keys and response bodies out of CI logs. Never automatically rerun an ambiguous chargeable operation. Document test cost, required permissions and explicit production opt-in.
- [ ] Add package documentation, licence, changelog and development commands. Update contribution guidance and shared architecture; label the new SDK as unpublished until verified public installation.
- [ ] Open a PR, review and merge only after required CI passes. Dispatch production integration on `main` before proceeding to distribution.

## Stage 2: registry and release governance

- [ ] Verify the registry name and ownership, versioning rules and actual publication mechanism. For monorepo modules, ensure the tag scheme is compatible with the ecosystem; use a distribution mirror only where required.
- [ ] Establish protected, authorised creation and immutable release tags, plus an approval gate wherever publication can occur directly. Verify tag signatures locally and keep release provenance auditable.
- [ ] Prefer OIDC/Trusted Publishing or native registry indexing. If an external repository must be updated, restrict credentials to the required repository and operations. Never introduce unnecessary persistent registry tokens or unreviewed third-party publishing actions.
- [ ] Rebuild and validate from the exact tagged source before publication. Isolate publishing privileges from build jobs; transfer only validated artefacts and verify integrity when transferring across jobs or repositories.
- [ ] Reconcile GitHub release notes only after public registry metadata confirms the intended package/version. Do not overwrite existing releases or move tags.
- [ ] Verify a fresh public install and production catalogue discovery. Update the repository SDK table, version badge, package instructions, organisation profile and product developer documentation once published.
- [ ] Document rollback/recovery, known limitations and outstanding validation. Avoid blind retries of partially completed publication.

See [RELEASING.md](RELEASING.md) for ecosystem-specific publication instructions. This checklist does not grant permission to create a release, publish a package or modify repository protections.
