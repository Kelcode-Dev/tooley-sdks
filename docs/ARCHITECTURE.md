# SDK architecture

The repository is a language-neutral monorepo; each SDK is independently released. The versioned OpenAPI snapshot describes the shared wire contract. JavaScript schema types are generated deterministically from the snapshot by a small deliberately limited generator; it fails on unsupported schema constructs. The transport and idiomatic methods are handwritten. Adding a tool does not change the SDK: tool input schemas, tariffs and retention are discovered at runtime. ESM re-exports the CommonJS implementation, avoiding separate client class identities.

The SDK does not run processors, settle credits, or own storage; the commercial REST API remains the sole authority. It does not implement payment forms, wallet recovery, telemetry, persistent credentials, automatic chargeable retries or local file writing. The only development dependency is the TypeScript compiler. The current compiler pin is the available locally tested 5.8.3; upgrading to the current supported compiler should be a deliberate validated change before release. The package has no runtime dependencies.

## Known contract discrepancy

The supplied API 1.3.0 snapshot declares `https://tooley.work` as the server; the user retrieved it from `https://api.tooley.work`. The snapshot is unchanged, and the SDK provisionally uses the latter. Verify upstream and refresh the snapshot before publishing. Runtime responses are not fully schema-validated. HTTP tests are mocked and do not establish live compatibility. CI and registry publishing must still be verified.
