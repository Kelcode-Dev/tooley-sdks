# Live integration tests

Optional maintainer tests against a compatible Tooley API. Normal CI and `npm test` do not make live requests. Run from `packages/js` after `npm ci` and `npm run build`.

Use a dedicated funded test wallet, with no concurrent activity. For `edge`, supply a separate zero-credit wallet. Optionally supply `TOOLEY_SECONDARY_API_TOKEN` for a separate funded wallet to exercise cross-wallet access checks; without it, the empty wallet is used for those checks. Set `TOOLEY_API_URL` to a trusted HTTPS API origin and supply `TOOLEY_API_TOKEN` and, for `edge`, `TOOLEY_EMPTY_API_TOKEN` through your local secret management mechanism. Never commit credentials or use customer wallets. The default production origin additionally requires `TOOLEY_ALLOW_PRODUCTION=1`.

```sh
npm run test:integration -- smoke
npm run test:integration -- positive
npm run test:integration -- negative
npm run test:integration -- edge
npm run test:integration -- cancel
```

| Mode | Coverage | Typical net credits |
|---|---|---:|
| smoke | Read-only catalogue and wallet | 0 |
| positive | JSON, multipart, replay, downloads and settlement | 10 |
| negative | Auth, validation, conflict and failed-job release | 2 |
| edge | Insufficient credits and wallet isolation | 2 |
| cancel | Queued cancellation or HTTP 409 refusal, with exact ledger closure | 0–2 |
| expiry | Successful outcome after output expiry | 0 |

Costs depend on current tariffs and actual execution; tests can consume credits even if an assertion fails. `edge` prints an expiry command and a conservative time to run it. Cancellation is timing-dependent: a successful queued cancellation must release the reservation and retain its terminal outcome on replay. If the job leaves the cancellable state window, HTTP 409 `J_NOT_CANCELABLE` is accepted only after verifying the terminal job and exact ledger closure and wallet balance. Both paths exit successfully when their assertions pass. The log explicitly identifies the path exercised; a refusal does not demonstrate successful queued cancellation, which is covered separately by deterministic backend regression tests. No automatic chargeable retry is attempted. If submission is ambiguous, use the printed key to investigate the existing job rather than resubmitting with a fresh key. The ledger checks require recent transactions and exclusive wallet access.

An optional `TOOLEY_TEST_ZIP_PATH` writes the synthetic ZIP output to a new local file (never overwrites an existing file). Test output contains job identifiers and idempotency keys; keep test logs private.

## Production workflow

The [JavaScript production integration workflow](../../../.github/workflows/js-integration.yaml) is manual only and runs on `main` in the official repository. Select `all` to run smoke, positive, negative, edge and cancel sequentially, or choose an individual mode. It uses the fixed production origin and requires all three repository secrets: `TOOLEY_API_TOKEN`, `TOOLEY_SECONDARY_API_TOKEN` and `TOOLEY_EMPTY_API_TOKEN`. The wallets must be distinct, with no reserved credits, and the empty wallet must have zero available credits. The funded secondary wallet is used for cross-wallet isolation; the empty wallet is used for insufficient-credit checks.

Public CI sets `TOOLEY_PUBLIC_TEST_LOGS=1`, which suppresses job identifiers, idempotency keys and the expiry command. For expiry coverage, run `edge` and then `expiry` privately as described above. Cancellation passes only when the applicable success or refusal assertions pass; other HTTP errors or accounting discrepancies fail the workflow. Do not automatically retry chargeable tests. Workflow concurrency prevents overlapping runs of this workflow, but maintainers must also avoid concurrent local or other SDK tests using the same wallets.

Restrict write access and protect `main`. For stronger enforcement of the branch restriction on credentials, maintainers can move these secrets to a protected GitHub environment restricted to `main` and configure the job to use that environment. The workflow does not stage or publish npm packages.
