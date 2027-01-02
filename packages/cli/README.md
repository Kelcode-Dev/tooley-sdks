# Tooley CLI

A standalone, catalogue-driven command-line client for the Tooley commercial API. It uses the official Go SDK, pinned to a published module version; it does not duplicate the API client or run tools locally. The CLI is independently versioned from the SDK.

Go 1.26 or later is required to build from source.

## Install

For development, after configuring the workspace described below, from `packages/cli` in a trusted checkout:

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

Run `tooley auth` to open the verification page. Enter the displayed user code and approve the request. For headless environments use `tooley auth --no-browser`. `tooley auth status` checks the stored credential; `tooley auth logout` revokes it remotely before removing it locally. Credentials expire after 30 days and are not refreshed automatically. A failed or ambiguous claim must not be retried; inspect Manage Credits before starting again.

The CLI prefers the OS keyring (Secret Service, macOS Keychain or Windows Credential Manager). On first authorisation on Linux/macOS, if the keyring cannot be accessed, an interactive terminal asks whether to use a private, **unencrypted** local file instead. Answering yes remembers the selection per API origin. Declining, EOF or non-interactive input never grants consent. For unattended first use, explicitly run `TOOLEY_CREDENTIAL_STORE=file tooley auth --no-browser` on a supported system. You do not need to export that variable for later commands.

The preference and any file credential live under the OS configuration directory's `tooley/` subdirectory (normally `~/.config/tooley/` on Linux), protected by owner-only directory and file permissions. Symlinks, hard-linked files, malformed preferences and insecure permissions are refused. A selected keyring or file store is never silently replaced if it becomes unavailable. `tooley auth status` reports the backend (`keyring` or `file`); logout revokes and removes the credential but retains the selection. Authentication and status reports include the UTC ISO 8601 `expires_at` alongside `expires_at_ms` when a stored credential is present.

`TOOLEY_CREDENTIAL_STORE=keyring` or `file` explicitly overrides the backend for an individual command. An authorisation remembers an explicit choice only if the previously selected backend is empty (or no selection exists); log out first before switching. Other commands do not change the remembered backend. For a legacy file credential created before selection was remembered, run `TOOLEY_CREDENTIAL_STORE=file tooley auth` once: it adopts the existing file without issuing another credential (the command checks the existing device and exits successfully if it is active). An inaccessible legacy keyring may still contain an authorised device; check Manage Credits before choosing the fallback. No file fallback is supported on Windows. Do not run simultaneous authentication or logout operations for the same origin.

An explicit `TOOLEY_API_TOKEN` overrides stored authentication for protected operations and is never persisted. Unset it before device authorisation or logout. Public operations remain anonymous. No credentials are accepted in CLI flags. 

Production origins are `https://api.tooley.work` and `https://tooley.work`. Runtime URL overrides are rejected. For a trusted development checkout, create a Go workspace at the repository root (if one does not already exist), and build a separate binary:

```sh
go work init ./packages/go ./packages/cli
# Until the matching SDK tag is published:
go work edit -replace=github.com/Kelcode-Dev/tooley-sdks/packages/go@v0.2.0=./packages/go
cd packages/cli
go build -ldflags '-X main.apiOrigin=https://tooley-api.gizzmoshifu.uk -X main.verificationOrigin=https://tooley.gizzmoshifu.uk' -o tooley-dev ./cmd/tooley
```

Do not commit the workspace or development binary. Development builds require `TOOLEY_API_TOKEN_ORIGIN` to match the compiled API origin when an explicit environment token is used. Use a token issued for that environment only. `tooley version` reports both compiled origins. Set `TOOLEY_REQUEST_TIMEOUT` to a positive Go duration to adjust the per-request timeout.

The development workspace uses the checkout's SDK before its independent release. Before tagging the CLI, publish the matching Go SDK version and run `GOWORK=off go mod tidy` in `packages/cli` to record its public module checksums.

## Commands

| Command | Purpose |
|---|---|
| `tooley auth [--no-browser]` | Authorise a device |
| `tooley auth status` | Check credential status |
| `tooley auth logout` | Revoke and remove the credential |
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
- Polling defaults to five minutes and one second between requests; change these with `--timeout` and `--interval` (minimum one second). The SDK honours HTTP 429 Retry-After when polling; if a command fails with a positive parsed Retry-After value, the CLI reports the delay on stderr. A failed submission is not automatically retried. A local interruption or timeout does not cancel the remote job. Use `jobs wait` or `jobs cancel` on a known job ID. No automatic chargeable retries.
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
