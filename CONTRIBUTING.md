# Contributing

Use the package-local npm commands and keep changes scoped to the relevant SDK. Add tests for behaviour changes, especially retries, auth and file transfer. Update the contract snapshot only from a verified API release; regenerate schema types using `npm run generate` from `packages/js`. Never commit credentials, customer data or generated tarballs. Submit a pull request with the motivation, tests and compatibility implications.
