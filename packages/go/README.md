# Tooley Go SDK

Official Go client for the Tooley commercial API (contract 1.4.0). Requires Go 1.26 or later. No third-party runtime dependencies.

The module is `github.com/Kelcode-Dev/tooley-sdks/packages/go`, imported as `tooley`.

## Installation

The Go SDK is a library, not a standalone executable. Run `go get` from within an existing Go module (a project with a `go.mod` file).

If you are starting a new project, first run the following from your project's directory:

```sh
go mod init example.com/myapp
```

Replace `example.com/myapp` with your own module path. Then add the SDK:

```sh
go get github.com/Kelcode-Dev/tooley-sdks/packages/go@v0.1.0
```

Use the published version you want to pin. `go install` is for executables and cannot install the SDK as a library.

## Usage

```go
client, err := tooley.NewClient(tooley.Config{APIToken: os.Getenv("TOOLEY_API_TOKEN")})
// Handle err before using client.
tools, err := client.ListTools(ctx)
// Handle err; tools.Tools contains the current catalogue.
```

All calls accept a caller-owned `context.Context`. Public discovery and purchase operations omit authentication; protected operations require an explicit token. The default origin is `https://api.tooley.work`. Custom origins must be trusted HTTPS origins. The default transport validates TLS, disables redirects and environment proxies, and uses fresh HTTP/1.1 connections to avoid automatic transport replays. This trades connection reuse and HTTP/2 performance for predictable one-shot submissions. An injected transport is trusted and must independently enforce those security and retry boundaries. Clients may be used concurrently; do not mutate the injected transport or shared input maps/readers concurrently.

## Operations

`ListTools`, `GetTool`, `SubmitJob`, `GetJob`, `CancelJob`, `WaitForJob`, `Run`, `ListOutputs`, `DownloadOutput`, `GetBalance`, `ListTransactions`, `ListCreditPacks`, `StartCheckout`, `GetPurchase`, `RedeemRetrieval`.

Generated wire types use `int64` for credits, byte lengths and timestamps; optional scalar fields are pointers, and optional or nullable values may both be nil. Free-form JSON objects use maps and decoded JSON numbers use `json.Number`. Types do not provide full runtime schema validation. Tool parameters are flat JSON objects discovered from the catalogue. `SubmissionOptions` accepts `ToolParams`, repeated `Upload` readers and an optional caller-provided idempotency key. Nil parameters become `{}`. An omitted key is generated using cryptographic randomness. Persist a key before submission if process-restart recovery is required.

`SubmitJob` submits once. `Run` submits once and polls. `WaitForJob` uses a bounded context deadline (default five minutes, one-second interval), honours 429 Retry-After, verifies job identity/state and returns terminal failed or cancelled jobs without resubmission. Local cancellation does not cancel remote jobs. `CancelJob` explicitly requests remote cancellation. No chargeable request or redemption is automatically retried. On ambiguous submission, retain and deliberately reuse the same key and identical inputs; rewind upload readers before deliberate replay. `*tooley.Error` carries safe HTTP status/code and recovery fields (`JobID`, `IdempotencyKey`); use `errors.As` and `errors.Is` for context cancellation. Do not log recovery fields, requests, responses, secrets or redemption results.

Multipart files spool to a private temporary file, which is closed and removed after use. Upload readers remain caller-owned, and the context cannot interrupt a reader blocked in `Read` unless the reader independently supports cancellation. Configure trusted temporary storage with sufficient space; no disk quota or secure erasure is provided. Downloads stream from the response; always close `Download.Body`. The client timeout (default 60 seconds) and caller context apply to the entire network transfer, including download consumption. JSON responses are bounded to 16 MiB; error parsing to 64 KiB. Suggested filenames and response headers are untrusted; callers control destination paths. Output expiry returns HTTP 410. Never persist credentials implicitly or invent the checkout acknowledgement.

## Development

From `packages/go` in the shared Dev Container:

```sh
python3 scripts/generate_types.py --check
go test -race ./...
go vet ./...
python3 scripts/test_package.py
```

Use `python3 scripts/generate_types.py` to regenerate types from the authoritative snapshot. The packaging test uses an isolated local Git repository and a synthetic version; no public registry credentials or network are required. Release tags are validated against the public Go module proxy and checksum database before a GitHub Release is announced. Live integration is separate and opt-in; see [integration/README.md](integration/README.md).

Device authorisation methods: `StartDeviceAuthorisation`, `ClaimDeviceAuthorisation`, `GetDeviceCredentialStatus` and `RevokeDeviceCredential`. Keep the grant secret in memory; never retry an ambiguous claim or log the returned device token. Poll only pending or explicit rate-limited responses.
