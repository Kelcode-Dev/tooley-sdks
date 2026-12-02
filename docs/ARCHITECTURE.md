# SDK architecture

The repository is a language-neutral monorepo; each SDK is independently versioned and released. The versioned OpenAPI snapshot describes the shared wire contract. Each SDK generates schema types deterministically from the snapshot using a deliberately limited language-specific generator that fails on unsupported schema constructs. Transports and idiomatic client methods are handwritten.

Adding a tool does not change the SDKs: tool input schemas, tariffs and retention are discovered at runtime.

## Language implementations

| | JavaScript / TypeScript | Python |
|---|---|---|
| Package directory | [packages/js](../packages/js) | [packages/python](../packages/python) |
| Distribution | [@kelcode/tooley](https://www.npmjs.com/package/@kelcode/tooley) | [kelcode-tooley](https://pypi.org/project/kelcode-tooley/) |
| Runtime | Node.js 22+ | Python 3.11+ |
| Transport | Native Fetch API | HTTPX |
| Client interface | Asynchronous | Synchronous and asynchronous |
| Direct runtime dependencies | None | HTTPX |
| Generated types | TypeScript declarations | TypedDict definitions |

The JavaScript SDK uses TypeScript for compilation and provides ESM and CommonJS entry points. ESM re-exports the CommonJS implementation, avoiding separate client class identities.

The Python SDK provides `TooleyClient` and `AsyncTooleyClient` through the `tooley` import namespace. Both expose the same operations using idiomatic snake_case methods and support context-managed client lifetimes and streamed downloads. The package includes a `py.typed` marker and is distributed as a pure Python wheel and source distribution.

## Shared responsibilities and trust boundaries

Neither SDK runs processors, settles credits or owns storage; the commercial REST API remains the sole authority. Neither implements payment forms, wallet recovery, telemetry, persistent credentials, automatic chargeable retries or automatic local file writing.

Both clients default to `https://api.tooley.work`, require a trusted HTTPS origin and disable redirects. Authentication credentials are supplied explicitly by the caller. Transport overrides are trusted and primarily intended for testing. Consumers remain responsible for credential storage, safe output paths and idempotency keys that need to survive process restarts.

Job submission and polling are separate operations. The convenience run methods submit once and wait for a terminal state; failed and cancelled jobs are returned for inspection. Polling honours HTTP 429 Retry-After within the applicable deadline. Local cancellation or timeout does not cancel remote execution. Chargeable submissions and one-time credential redemption are never automatically retried.

Binary output is streamed rather than automatically written to disk. The caller must consume outputs within their retention window and choose a safe destination.

## Contract and validation

The commercial API 1.3.0 snapshot in [contracts/openapi.json](../contracts/openapi.json) declares the production origin, matching both SDK defaults. Generated types describe wire responses but do not provide full runtime schema validation.

Each SDK has its own CI and package validation:

- JavaScript checks generated types, compilation, mocked HTTP behaviour and packed-package ESM, CommonJS and TypeScript consumer imports
- Python checks generated types, synchronous and asynchronous mocked HTTP behaviour, dependency consistency, wheel and source distribution contents and installed-wheel behaviour
- Both perform dependency auditing as part of CI; separate opt-in live integration suites validate API compatibility using dedicated test wallets

Production integration workflows share a concurrency group to prevent overlapping use of those wallets. See [CONTRIBUTING.md](../CONTRIBUTING.md) for local checks.

## Distribution and release boundaries

Language-specific signed release tags identify independent versions. JavaScript uses npm Trusted Publishing with staged publication and maintainer approval. Python uses PyPI Trusted Publishing with a separate build and publishing job. Both use short-lived OIDC authentication rather than persistent registry credentials.

GitHub Releases are reconciled against public registry metadata after publication. See [RELEASING.md](RELEASING.md) for the release procedures.
