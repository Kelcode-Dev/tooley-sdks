# Live integration tests

Optional maintainer tests against a compatible Tooley API. Normal CI and `npm test` do not make live requests. Run from `packages/js` after `npm ci` and `npm run build`.

Use a dedicated funded test wallet, with no concurrent activity. For `edge`, supply a separate zero-credit wallet. Set `TOOLEY_API_URL` to a trusted HTTPS API origin and supply `TOOLEY_API_TOKEN` and, for `edge`, `TOOLEY_EMPTY_API_TOKEN` through your local secret management mechanism. Never commit credentials or use customer wallets. The default production origin additionally requires `TOOLEY_ALLOW_PRODUCTION=1`.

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
| cancel | Queued cancellation and reservation release | 0–2 |
| expiry | Successful outcome after output expiry | 0 |

Costs depend on current tariffs and actual execution; tests can consume credits even if an assertion fails. `edge` prints an expiry command and a conservative time to run it. Cancellation is timing-dependent; exit code 2 means inconclusive. No automatic chargeable retry is attempted. If submission is ambiguous, use the printed key to investigate the existing job rather than resubmitting with a fresh key. The ledger checks require recent transactions and exclusive wallet access.

An optional `TOOLEY_TEST_ZIP_PATH` writes the synthetic ZIP output to a new local file (never overwrites an existing file). Test output contains job identifiers and idempotency keys; keep test logs private.
