# SDK architecture

The repository is a language-neutral monorepo; each SDK is independently versioned and released. The versioned OpenAPI snapshot describes the shared wire contract. Each SDK generates schema types deterministically from the snapshot using a deliberately limited language-specific generator that fails on unsupported schema constructs. Transports and idiomatic client methods are handwritten.

Adding a tool does not change the SDKs: tool input schemas, tariffs and retention are discovered at runtime.

## Language implementations

| | JavaScript / TypeScript | Python | PHP | Go |
|---|---|---|---|---|
| Package directory | [packages/js](../packages/js) | [packages/python](../packages/python) | [packages/php](../packages/php) | [packages/go](../packages/go) |
| Distribution | [@kelcode/tooley](https://www.npmjs.com/package/@kelcode/tooley) | [kelcode-tooley](https://pypi.org/project/kelcode-tooley/) | [kelcode/tooley](https://packagist.org/packages/kelcode/tooley) | [Go module](https://pkg.go.dev/github.com/Kelcode-Dev/tooley-sdks/packages/go) |
| Runtime | Node.js 22+ | Python 3.11+ | 64-bit PHP 8.3+ | Go 1.26+ |
| Transport | Native Fetch API | HTTPX | Native cURL | Native net/http |
| Client interface | Asynchronous | Synchronous and asynchronous | Synchronous | Context-aware, concurrent-safe client |
| Direct runtime dependencies | None | HTTPX | PHP cURL and JSON extensions; no Composer runtime packages | None |
| Generated types | TypeScript declarations | TypedDict definitions | PHPStan-compatible array shapes | Go structs |

The JavaScript SDK uses TypeScript for compilation and provides ESM and CommonJS entry points. ESM re-exports the CommonJS implementation, avoiding separate client class identities.

The Python SDK provides `TooleyClient` and `AsyncTooleyClient` through the `tooley` import namespace. Both expose the same operations using idiomatic snake_case methods and support context-managed client lifetimes and streamed downloads. The package includes a `py.typed` marker and is distributed as a pure Python wheel and source distribution.

The PHP SDK provides a synchronous `Kelcode\Tooley\TooleyClient` using native cURL and PSR-4 autoloading, with no framework dependency. Repeated file parts are encoded using a disk-backed temporary stream; binary downloads are received into a temporary file and exposed as chunks. Temporary files are automatically cleaned up; callers must provide sufficient private temporary space and control final output destinations. The official Packagist package is distributed through the release-only `tooley-php` mirror.

The Go SDK uses standard-library `net/http`, generated wire structs and explicit caller contexts. Its default transport uses fresh HTTP/1.1 connections, disables redirects and environment proxies, and avoids automatic request replays. Multipart uploads spool to private temporary storage; downloads are caller-owned response streams. The Go module is published through signed subdirectory release tags; public proxy and checksum database verification check the exact tagged module.

## Command-line interface

The [CLI](../packages/cli/README.md) is a separate Go module depending on a pinned, published version of the Go SDK. It delegates discovery, transport, authentication, submission and polling to that SDK; it neither duplicates the transport nor generates another set of wire types. Commands are driven by public tool slugs and JSON parameters, not a static processor inventory.

The initial interface is non-interactive and uses environment-only API credentials. It accepts caller-owned, persisted idempotency keys or generates a cryptographically random UUIDv4 for each unkeyed submission, writes requested JSON results to stdout and safe diagnostics to stderr, and downloads to explicit, non-overwriting destinations. Browser-based credential issuance requires a separately designed API flow and is not implemented.

## Shared responsibilities and trust boundaries

No SDK runs processors, settles credits or owns storage; the commercial REST API remains the sole authority. None implements payment forms, wallet recovery, telemetry, persistent credentials, automatic chargeable retries or automatic writing to caller output paths.

All clients default to `https://api.tooley.work`, require a trusted HTTPS origin and disable redirects. Authentication credentials are supplied explicitly by the caller. Transport overrides are trusted and primarily intended for testing. Consumers remain responsible for credential storage, safe output paths and idempotency keys that need to survive process restarts.

Job submission and polling are separate operations. The convenience run methods submit once and wait for a terminal state; failed and cancelled jobs are returned for inspection. Polling honours HTTP 429 Retry-After within the applicable deadline. Local cancellation or timeout does not cancel remote execution. Chargeable submissions and one-time credential redemption are never automatically retried.

Binary output is exposed as a stream or byte chunks rather than automatically written to a caller output path. PHP temporarily spools uploads and downloads to disk. The caller must consume outputs within their retention window and choose a safe destination.

## Contract and validation

The commercial API 1.3.0 snapshot in [contracts/openapi.json](../contracts/openapi.json) declares the production origin, matching all SDK defaults. Generated types describe wire responses but do not provide full runtime schema validation.

Each SDK has its own CI and package validation:

- JavaScript checks generated types, compilation, mocked HTTP behaviour and packed-package ESM, CommonJS and TypeScript consumer imports
- Python checks generated types, synchronous and asynchronous mocked HTTP behaviour, dependency consistency, wheel and source distribution contents and installed-wheel behaviour
- PHP checks generated array shapes, mocked HTTP behaviour, loopback HTTPS/cURL wire compatibility and Composer archive and consumer installation
- Go checks generated wire structs, mocked and real TLS transport behaviour, race detection, vet and a tagged module archive and clean consumer from an isolated SHA-256 Git repository
- All perform dependency auditing as part of CI; separate opt-in live integration suites validate API compatibility using dedicated test wallets

The four mandatory SDK CI workflows and the CLI CI workflow use a common Git-based change detector. Only affected SDKs run their expensive matrices for ordinary pull requests and main pushes, while shared or unknown changes select all SDKs. Documentation-only changes outside packages can skip every SDK and CLI matrix. Each stable aggregate check requires successful routing and explicitly checks the expected job results. Uncertain comparisons, manual dispatch and applicable tag events run full suites.

Production integration workflows share a concurrency group to prevent overlapping use of those wallets. See [CONTRIBUTING.md](../CONTRIBUTING.md) for local checks.

## Distribution and release boundaries

Language-specific signed release tags identify independent versions. JavaScript uses npm Trusted Publishing with staged publication and maintainer approval. Python uses PyPI Trusted Publishing with a separate build and publishing job. The npm and PyPI workflows use short-lived OIDC authentication rather than persistent registry credentials.

For published SDKs, GitHub Releases are reconciled against public registry metadata after publication. New SDKs follow the [onboarding checklist](SDK-ONBOARDING.md). See [RELEASING.md](RELEASING.md) for the release procedures.
