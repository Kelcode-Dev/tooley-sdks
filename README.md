# Tooley SDKs

Official software development kits for the [Tooley commercial API](https://tooley.work/docs/api). Tooley provides deterministic file, document, image and data processing through a prepaid API.

| SDK | Package | Status |
|---|---|---|
| JavaScript / TypeScript (Node.js) | `@kelcode/tooley` | Initial release candidate |

See the [JavaScript SDK README](packages/js/README.md) for usage and [release guide](docs/RELEASING.md) for maintainer setup. The [API contract](contracts/openapi.json) is the supplied production OpenAPI 3.1 snapshot, API 1.3.0, application 0.25.2.

The platform itself is not part of this repository. Each SDK has independent versions; new tools are discovered dynamically rather than compiled into SDK releases.

Licensed under [Apache 2.0](LICENSE).
