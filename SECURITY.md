# Security

## Reporting vulnerabilities

Do not open public issues containing credentials, private documents or vulnerability details. Use GitHub's private vulnerability reporting if enabled, or report privately through the [Tooley contact page](https://tooley.work/contact). If the Tooley contact page is unavailable, use the [Kelcode contact page](https://kelcode.co.uk/contact/).

Do not include API tokens, customer documents or other sensitive data in an initial report.

## Credential handling

If a Tooley token is exposed, rotate it through the wallet-management journey on the [Tooley website](https://tooley.work). Both SDKs are intended for trusted server-side execution, not browser distribution. Keep credentials in caller-managed secret storage and never include them in source code or logs.
