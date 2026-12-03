# Live integration tests

Maintainer-only, opt-in tests. Use three distinct dedicated test wallets (two funded and one empty), with no outstanding reservations. Never use customer wallets or overlap tests against the same wallets.

Set `TOOLEY_API_URL`, `TOOLEY_API_TOKEN`, `TOOLEY_SECONDARY_API_TOKEN` and `TOOLEY_EMPTY_API_TOKEN` using secret management. Production requires `TOOLEY_ALLOW_PRODUCTION=1`. From `packages/go`, run `go run ./integration all` or one of `smoke`, `positive`, `negative`, `edge`, `cancel`.

The full suite consumes credits (approximately 14–16 at previously observed tariffs; tariffs are discovered at runtime). It checks catalogue, authentication, JSON and multipart execution, exact settlement/release, idempotency replay/conflict, invalid parameters, insufficient credits, owner isolation and cancellation. A successful queued cancellation and a verified HTTP 409 after worker claim are distinct outcomes. Expiry is covered by the existing JavaScript suite. Checkout/redemption are offline-only tests.

The manual GitHub workflow is restricted to main in the official repository and shares the `tooley-production-integration` concurrency group. Logs omit job IDs, keys, wallet data and response bodies. Investigate a failed chargeable request before any retry; it may already have been accepted.
