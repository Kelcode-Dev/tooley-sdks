# Contributing

Use the package-local npm commands and keep changes scoped to the relevant SDK. Add tests for behaviour changes, especially retries, auth and file transfer. Update the contract snapshot only from a verified API release; regenerate schema types using `npm run generate` from `packages/js`. Never commit credentials, customer data or generated tarballs. Submit a pull request with the motivation, tests and compatibility implications.

For JavaScript, run `npm ci`, `npm test` and `npm run test:package` in `packages/js`. Live integration tests are optional and separately documented in [the integration guide](packages/js/integration/README.md). Maintainers follow the [release guide](docs/RELEASING.md).
