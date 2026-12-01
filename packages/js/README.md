# @kelcode/tooley

Official server-side Node.js SDK for Tooley's commercial API. Supports Node.js 22 and later, JavaScript ESM and CommonJS, and TypeScript declarations. No runtime dependencies. Initial release candidate; registry installation is available only after publication.

```sh
npm install @kelcode/tooley
```

```js
import { TooleyClient } from '@kelcode/tooley';
const client = new TooleyClient({ apiToken: process.env.TOOLEY_API_TOKEN });
const { tools } = await client.listTools();
const balance = await client.getBalance();
```

For CommonJS use `const { TooleyClient } = require('@kelcode/tooley')`.

## Client options

`apiToken` is optional for public operations; authenticated operations require it. Pass it explicitly from your own secret management system. `baseUrl` overrides the default `https://api.tooley.work` and must be a trusted HTTPS origin. The supplied production OpenAPI snapshot declares the same default origin. `timeoutMs` defaults to 60 seconds per HTTP request (including response consumption). `fetch` is an optional trusted transport override, primarily for testing. The client does not follow redirects, persist credentials or emit telemetry. Never embed tokens in browser code or log them.

## Methods

| Method | Behaviour |
|---|---|
| `listTools()` / `getTool(slug)` | Discover live catalogue, prices, file limits and parameter schemas |
| `submitJob(slug, options)` | Admit one asynchronous job, reserving credits |
| `getJob(id)` / `cancelJob(id)` | Read status or cancel an eligible queued job |
| `waitForJob(id, options)` | Poll until result, failed or cancelled |
| `run(slug, options)` | Submit once, then poll to a terminal state |
| `listOutputs(id)` / `downloadOutput(id, index)` | List outputs and stream binary bytes |
| `getBalance()` / `listTransactions(limit?)` | Wallet balance and ledger |
| `listCreditPacks()` | Public credit-package catalogue |
| `startCheckout(packId, request)` / `getPurchase(id)` | Start hosted checkout and read its status |
| `redeemRetrieval(request)` | Exchange a one-time secret for the API token |

All methods accept an optional request option with `signal: AbortSignal`. `listTransactions` takes this as its second argument. `submitJob` accepts `params`, `files`, `idempotencyKey`, `signal`. `run` adds `wait` with `intervalMs` (default 1000), `timeoutMs` (default 300000) and `signal`.

## Execution

Consult `getTool(slug)` before submitting: for tools with `input.files.min === 0` send `params` only; otherwise pass `files` as an array of `{data: Blob, filename: string}`. Use `openAsBlob` from `node:fs` for file-backed Blobs without explicitly reading the entire file into memory. The SDK sends flat JSON for parameter-only tools and multipart with repeated `files` and a JSON `params` field for file tools. It does not implement tool-specific validation; the server remains authoritative. Browser-only pasted-text inputs are not commercial API parameters.

`run` and `waitForJob` return the terminal job even if it failed or was cancelled; check `job.state` and `job.error`. Polling timeout or local abort does not cancel server-side execution. `downloadOutput` returns a Web ReadableStream plus content headers. Consume it promptly before the retention deadline, using `Readable.fromWeb` and `pipeline` from Node's stream modules if writing to disk. Choose your own safe output path rather than trusting the suggested filename.

## Credits and retries

Admission reserves the price; success settles the reservation; failure or eligible cancellation releases it. The SDK never retries chargeable submissions automatically. Supply a stable `idempotencyKey` (1–200 printable non-space ASCII characters) for each logical request and reuse it with identical input and parameters after an ambiguous failure. If omitted, a random key is generated and exposed as `error.idempotencyKey` on SDK submission errors. For recovery across process restarts, persist your own key before submitting. A new key may create a new chargeable job. Polling honours HTTP 429 Retry-After within its deadline. `run` exposes the known `jobId` on SDK polling errors.

`TooleyApiError` carries `status`, `code`, `message` and optional `retryAfterMs`. A `TooleyTransportError` may include a recognised `transportCode` (for example `ENOTFOUND`); raw transport exceptions are not retained. Polling errors include the known `jobId`. Other errors include `TooleyTimeoutError`, `TooleyAbortedError` and `TooleyProtocolError`. The SDK does not validate every JSON response against the schema at runtime. A job's `error.retryable` is an advisory signal; the SDK does not resubmit on that basis.

## Purchasing

The hosted checkout request requires `email`, `email_confirmation` and the customer's exact immediate-service `ack` from the website. The SDK never invents or supplies that acknowledgement. Redemption requires `retrieval_id` and `secret`; never automatically retry a one-time redemption or log its response. Use the [Tooley website](https://tooley.work) for credential recovery.

## Development

From this package: `npm ci`, `npm test`, `npm run test:package`. Live integration tests are opt-in and may consume credits; see the repository integration guide.
