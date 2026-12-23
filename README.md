# Tooley SDKs

[![Licence: Apache 2.0](https://img.shields.io/badge/licence-Apache%202.0-blue.svg)](LICENSE)

Official software development kits for the [Tooley commercial API](https://tooley.work/docs/api). Tooley provides deterministic file, document, image and data processing through a prepaid API.

## Official SDKs

| SDK | Package | Version | Monthly downloads | CI |
|---|---|---|---|---|
| [JavaScript / TypeScript](packages/js/README.md) (Node.js 22+) | [`@kelcode/tooley`](https://www.npmjs.com/package/@kelcode/tooley) | [![npm version](https://img.shields.io/npm/v/%40kelcode%2Ftooley?logo=npm)](https://www.npmjs.com/package/@kelcode/tooley) | [![npm monthly downloads](https://img.shields.io/npm/dm/%40kelcode%2Ftooley)](https://www.npmjs.com/package/@kelcode/tooley) | [![JavaScript CI](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/js-ci.yaml/badge.svg?branch=main)](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/js-ci.yaml) |
| [Python](packages/python/README.md) (3.11+) | [`kelcode-tooley`](https://pypi.org/project/kelcode-tooley/) | [![PyPI version](https://img.shields.io/pypi/v/kelcode-tooley?logo=pypi)](https://pypi.org/project/kelcode-tooley/) | [![PyPI monthly downloads](https://img.shields.io/pypi/dm/kelcode-tooley)](https://pypi.org/project/kelcode-tooley/) | [![Python CI](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/python-ci.yaml/badge.svg?branch=main)](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/python-ci.yaml) |
| [PHP](packages/php/README.md) (64-bit PHP 8.3+) | [`kelcode/tooley`](https://packagist.org/packages/kelcode/tooley) | [![Packagist version](https://img.shields.io/packagist/v/kelcode/tooley?logo=packagist)](https://packagist.org/packages/kelcode/tooley) | [![Packagist monthly downloads](https://img.shields.io/packagist/dm/kelcode/tooley)](https://packagist.org/packages/kelcode/tooley) | [![PHP CI](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/php-ci.yaml/badge.svg?branch=main)](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/php-ci.yaml) |
| [Go](packages/go/README.md) (1.26+) | [`github.com/Kelcode-Dev/tooley-sdks/packages/go`](https://pkg.go.dev/github.com/Kelcode-Dev/tooley-sdks/packages/go) | [![Go release](https://img.shields.io/github/v/release/Kelcode-Dev/tooley-sdks?filter=packages%2Fgo%2Fv%2A&label=go&logo=go)](https://pkg.go.dev/github.com/Kelcode-Dev/tooley-sdks/packages/go) | Not available | [![Go CI](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/go-ci.yaml/badge.svg?branch=main)](https://github.com/Kelcode-Dev/tooley-sdks/actions/workflows/go-ci.yaml) |

### Installation

**JavaScript / TypeScript**

```sh
npm install @kelcode/tooley
```

**Python**

```sh
pip install kelcode-tooley
```

**PHP**

```sh
composer require kelcode/tooley
```

**Go**

The Go SDK is a library, not a standalone executable. Run `go get` from within an existing Go module (a project with a `go.mod` file).

If you are starting a new project, first run the following from your project's directory:

```sh
go mod init example.com/myapp
```

Replace `example.com/myapp` with your own module path. Then add the SDK:

```sh
go get github.com/Kelcode-Dev/tooley-sdks/packages/go
```

`go install` is for executables and is not used to add this SDK.

See the respective SDK README for usage, and [GitHub Releases](https://github.com/Kelcode-Dev/tooley-sdks/releases) for release notes.

## CLI

The [Tooley CLI](packages/cli/README.md) is an independently versioned, catalogue-driven executable built on the Go SDK. It is currently unreleased. Unlike the library SDK, it will be installable using `go install` or a standalone binary.

## Shared API contract

The [API contract](contracts/openapi.json) is the commercial OpenAPI 3.1 snapshot (API v1.3.0).

The platform itself is not part of this repository. Each SDK has independent versions; new tools are discovered dynamically rather than compiled into SDK releases.

For contributions, see [CONTRIBUTING.md](CONTRIBUTING.md). New SDKs follow the [SDK onboarding checklist](docs/SDK-ONBOARDING.md).

Licensed under [Apache 2.0](LICENSE).
