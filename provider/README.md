# Native Convex provider

This directory contains the Go implementation of the provider. It calls the
Convex Management API directly and uses the application's installed CLI for
code deployment. The public TypeScript SDK lives in [`sdk/nodejs/`](../sdk/nodejs/).

## Start developing

From the repository root:

```sh
pnpm install --frozen-lockfile
pnpm deps:go
pnpm build
pnpm test
```

`pnpm build` writes the native executable to `provider/bin/` and compiles the
TypeScript SDK. See [contributor setup](../docs/development.md) for tool versions
and quality checks, and [local example setup](../examples/README.md#running-an-example)
for plugin installation.

## Find your way around

| Path                          | Purpose                                                            |
| ----------------------------- | ------------------------------------------------------------------ |
| `cmd/pulumi-resource-convex/` | Native plugin entry point                                          |
| `internal/resources/`         | Reconciled infrastructure, configuration and credentials           |
| `internal/functions/`         | Read-only discovery functions                                      |
| `internal/operations/`        | Explicit actions and their execution records                       |
| `internal/code/`              | Source tracking, isolated staging and CLI execution                |
| `internal/provider/`          | Registration, schema metadata and the npm README source            |
| `api/`                        | Pinned API contract, operation inventory and verification evidence |
| `tools/`                      | Contract, schema, SDK and documentation generation                 |
| `tests/`                      | Engine, CLI and separately gated live acceptance tests             |

After changing the public schema, run `pnpm generate` and inspect the diff.
Use `pnpm generate:check` in read-only verification. Don't edit generated SDK
files or the generated HTTP client by hand.

Ordinary tests use fixtures and do not need Convex credentials. Live acceptance
requires explicit authorization, a dedicated test scope and ownership-tracked
cleanup. Read [test guidance](../docs/testing.md) and
[acceptance controls](../docs/acceptance.md) before running it.
