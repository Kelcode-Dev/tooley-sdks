# Tooley CLI

A standalone, catalogue-driven command-line client for the Tooley commercial API. It uses the official Go SDK, pinned to a published module version; it does not duplicate the API client or run tools locally. The CLI is independently versioned from the SDK.

Go 1.26 or later is required to build from source.

## Install

For development, from `packages/cli` in a trusted checkout:

```sh
go install ./cmd/tooley
```

Install a published CLI version from anywhere, including outside an existing module. For example:

```sh
go install github.com/Kelcode-Dev/tooley-sdks/packages/cli/cmd/tooley@v0.1.0
```

Unlike the library SDK's `go get`, this command installs an executable and does not require an existing Go module. Ensure the Go binary directory (`GOBIN`, or `GOPATH/bin` by default) is on your PATH.

Alternatively, download the matching Linux, macOS or Windows archive from [GitHub Releases](https://github.com/Kelcode-Dev/tooley-sdks/releases) (no Go installation required). Verify the archive against `SHA256SUMS` and its GitHub build provenance before extracting it. With GitHub CLI, for example (adjust the filename and version to match the release):

```sh
gh attestation verify tooley-v0.1.0-linux-amd64.tar.gz \
  --repo Kelcode-Dev/tooley-sdks \
  --signer-workflow Kelcode-Dev/tooley-sdks/.github/workflows/cli-ci.yaml \
  --source-ref refs/tags/packages/cli/v0.1.0 --deny-self-hosted-runners
```

## Authentication

Set `TOOLEY_API_TOKEN` securely in the environment for protected operations. Public catalogue discovery and credit pack listing do not require or send a token. No credentials are accepted via CLI flags, written to disk or logged. Browser-based authentication and persistent CLI-specific credentials are not implemented.

The default API origin is `https://api.tooley.work`. For trusted test environments only, set `TOOLEY_API_URL` to an HTTPS origin. This also changes where authenticated requests send your token. The SDK enforces TLS and disables redirects and environment proxies. Set `TOOLEY_REQUEST_TIMEOUT` to a positive Go duration to override the SDK's 60-second per-request timeout, including downloads.

## Commands

| Command | Purpose |
|---|---|
| `tooley tools list` | Discover the current published API catalogue |
| `tooley tools describe SLUG` | Inspect parameters, file rules, price and retention |
| `tooley tools submit SLUG` | Submit once; return the job ID |
| `tooley tools run SLUG` | Submit once, wait for terminal state and optionally download a single output |
| `tooley jobs status ID` | Inspect a job |
| `tooley jobs wait ID` | Poll an existing job without submitting it again |
| `tooley jobs cancel ID` | Explicitly request remote cancellation |
| `tooley jobs outputs ID` | List available output indices |
| `tooley jobs download ID --index N --output PATH` | Download a selected output |
| `tooley wallet balance` | Check available and reserved credits |
| `tooley wallet transactions --limit N` | Inspect wallet transactions |
| `tooley credits packs` | List public credit packs |
| `tooley version` | Report CLI, linked Go SDK and API contract versions |

Run `tooley help` for supported flags. To run any published tool, use its slug from `tools list`. Parameters are tool-specific; inspect the live schema with `tools describe`. Supply a JSON object via `--params`, `--params-file PATH` or `--params-file -` (standard input). Use the latter two for sensitive parameters rather than exposing them in process arguments. Repeat `--file PATH` for file inputs. Each path must refer to a readable regular file.

### Image compression

Inspect the tool before submitting:

```sh
tooley tools describe image-to-size
```

Submit one image and download the result (the CLI generates an idempotency key if none is supplied):

```sh
tooley tools run image-to-size --file photo.jpg \
  --params '{"target_bytes":512000,"output_format":"jpeg"}' \
  --output compressed.jpg
```

This consumes credits if successful. For directory processing, loop over input files and choose a distinct output path. Unset any previous `TOOLEY_IDEMPOTENCY_KEY` to generate a fresh key for each invocation, or pass a distinct persisted key per logical job for restart-safe automation. Do not reuse a key for different inputs. Tool parameters, prices and availability come from the server; no tool catalogue is compiled into the CLI.

## Automation and recovery

- Successful results are JSON on stdout, suitable for tools such as jq. The run command returns an object with `submission`, optional terminal `job` and `downloaded`; on a polling or download failure it still returns the known submission ID. Other commands return the API response or a download acknowledgement. Treat results as private data and avoid collecting them in shared CI logs.
- Exit status: 0 success, 1 request/IO/protocol failure, 2 invalid usage or configuration, 3 terminal failed/cancelled job when running or waiting, 130 interrupted. Status queries and cancellation requests return success if the request succeeds, independently of the reported job state.
- The CLI uses `--idempotency-key` first, then a non-empty `TOOLEY_IDEMPOTENCY_KEY`, otherwise generates a cryptographically random UUIDv4 for each submission. Generated keys are returned in the top-level `idempotency_key` JSON field on stdout, including on submission failure, for deliberate recovery. Supplied keys are not echoed. Do not log this recovery data. If process termination or stdout loss is possible, persist a unique key before submission and supply it explicitly. Never retry with a new key after an ambiguous submission; reuse the original key and identical inputs only after investigating the outcome.
- Polling defaults to five minutes and one second between requests; change these with `--timeout` and `--interval` (minimum one second). The SDK honours HTTP 429 Retry-After. A local interruption or timeout does not cancel the remote job. Use `jobs wait` or `jobs cancel` on a known job ID. No automatic chargeable retries.
- `--output` on `tools run` downloads only when exactly one output is listed. Multiple outputs require explicit per-index downloads. The destination's parent must exist, and the destination must not already exist. The CLI streams to a private temporary file in that directory and publishes it through an exclusive hard link only after a complete download. Filesystems without hard-link support fail safely; no overwrite fallback. The SDK uses private temporary storage for multipart uploads. Neither mechanism provides secure erasure.
- File contents and tool results may contain personal or sensitive information. All processing occurs remotely; ensure you are entitled to upload the inputs and retrieve outputs before expiry.

## Development

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -race -count=1 ./...
python3 scripts/test_package.py
```

Tests use a local TLS fixture and a synthetic tagged CLI module; the packaging test resolves the published Go SDK from the public Go proxy and checksum database. No production credentials or paid jobs are used. See the [release guide](../../docs/RELEASING.md) for the independent CLI release procedure.
