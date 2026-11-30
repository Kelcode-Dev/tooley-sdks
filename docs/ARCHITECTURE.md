# SDK architecture

The repository is a language-neutral monorepo; each SDK is independently released. The versioned OpenAPI snapshot describes the shared wire contract. JavaScript schema types are generated deterministically from the snapshot by a small deliberately limited generator; it fails on unsupported schema constructs. The transport and idiomatic methods are handwritten. Adding a tool does not change the SDK: tool input schemas, tariffs and retention are discovered at runtime. ESM re-exports the CommonJS implementation, avoiding separate client class identities.

The SDK does not run processors, settle credits, or own storage; the commercial REST API remains the sole authority. It does not implement payment forms, wallet recovery, telemetry, persistent credentials, automatic chargeable retries or local file writing. The only development dependency is the TypeScript compiler. The current compiler pin is the available locally tested 5.8.3; upgrading to the current supported compiler should be a deliberate validated change before release. The package has no runtime dependencies.

## Contract and validation

The supplied production API 1.3.0 snapshot declares `https://api.tooley.work`, matching the SDK default. Runtime responses are not fully schema-validated. HTTP tests are mocked and do not establish live compatibility. CI and registry publishing must still be verified.
