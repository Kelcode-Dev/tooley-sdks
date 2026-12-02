# Live integration tests

Maintainer-only, opt-in tests. Use a trusted API origin and three distinct dedicated test wallets (two funded and one empty). All wallets must have zero outstanding reservations; never use customer wallets or run concurrently against the same wallets.

From `packages/php`, run `composer install --no-dev --no-plugins --no-scripts` and set `TOOLEY_API_URL`, `TOOLEY_API_TOKEN`, `TOOLEY_SECONDARY_API_TOKEN` and `TOOLEY_EMPTY_API_TOKEN` through secret management. Production additionally requires `TOOLEY_ALLOW_PRODUCTION=1`.

Run `php integration/test-integration.php all` or an individual mode: `smoke`, `positive`, `negative`, `edge`, `cancel`. The suite covers catalogue and wallet authentication, flat JSON and multipart execution, idempotent replay/conflict, settlement and release, validation failures, insufficient credits, wallet isolation and cancellation. Queued cancellation and verified HTTP 409 refusal are distinct valid outcomes. The full suite consumes dedicated wallet credits (approximately 14–16 at the previously observed tariffs; actual costs are discovered at runtime). Expiry remains covered by the JavaScript suite. No checkout or redemption requests are sent to production.

The GitHub workflow is manual, restricted to `main` in the official repository, and shares the existing `tooley-production-integration` concurrency group. Public logs contain no job IDs, idempotency keys, response bodies or wallet data. For private local investigation only, `TOOLEY_PRIVATE_TEST_LOGS=1` prints job IDs and submission keys; never enable this in public CI. A chargeable operation may have succeeded even when a test fails. Investigate its outcome instead of retrying blindly.
