# typescript-sdk Specification

## Purpose

Provide an idiomatic TypeScript interface to the native Convex provider with reproducible generation, documented configuration, usable examples, and reliable package/plugin distribution.

## Requirements

### Requirement: Agreed source layout

The repository SHALL place the Go provider implementation and its tests in `provider/`, the TypeScript SDK and SDK tests in `sdk/nodejs/`, and runnable consumer examples in `examples/`. The root package SHALL orchestrate the pnpm workspace rather than serve as a second public SDK.

#### Scenario: A contributor opens the repository
- **WHEN** the contributor follows package development instructions
- **THEN** the instructions identify `provider/`, `sdk/nodejs/`, and `examples/` as their respective source locations

### Requirement: TypeScript-only public SDK

The public npm package SHALL be named `@l3dev/pulumi-convex` and generated from the provider schema. Initial release automation SHALL build, test, and publish only the TypeScript consumer SDK, without requiring Python or Go consumer packages.

#### Scenario: The consumer package is packed
- **WHEN** the Node.js SDK release artifact is created
- **THEN** its manifest uses the agreed npm name and includes executable JavaScript, TypeScript declarations, and required plugin metadata

#### Scenario: A release is validated
- **WHEN** SDK release checks run
- **THEN** they require the TypeScript SDK and native provider artifacts but no Python or Go consumer SDK artifacts

### Requirement: Idiomatic Pulumi TypeScript API

Resources SHALL expose typed inputs and outputs, standard resource options, stable type tokens, supported static lookups, and documented import forms. Queries SHALL expose ordinary and output-form variants. Operation resources SHALL be visibly distinct from read functions.

#### Scenario: A resource output is used as an input
- **WHEN** a consumer passes a project's output ID to a deployment
- **THEN** TypeScript accepts the expression and Pulumi preserves the dependency

#### Scenario: A query depends on an output
- **WHEN** a consumer uses an output-form query with a resource-derived argument
- **THEN** the query resolves through the Pulumi dependency model without handwritten promise conversion

### Requirement: Explicit and default provider configuration

Consumers SHALL be able to configure a default provider through `convex` configuration or pass explicit provider instances. Token configuration SHALL be secret, and provider routing SHALL work with normal resource options and invoke options.

#### Scenario: Two teams use explicit providers
- **WHEN** a program associates resources and functions with different provider instances
- **THEN** each operation uses the intended team's configuration

#### Scenario: A configured token is previewed
- **WHEN** default provider configuration contains a secret token
- **THEN** the token is not rendered as plaintext in resource or provider outputs

### Requirement: Reproducible generated artifacts

The provider schema, Node.js SDK, plugin version, and package version SHALL agree. Generation SHALL be deterministic with pinned tools, and generated files SHALL be identified separately from handwritten overlays and tests.

#### Scenario: A generated SDK is stale
- **WHEN** schema generation changes the public API but the committed SDK is not regenerated
- **THEN** CI fails on the generated-artifact difference

### Requirement: Supported native plugin installation

A clean consumer outside the repository SHALL install the packed SDK and discover the matching provider binary without workspace symlinks or a Go toolchain. Supported release targets SHALL include Windows x64 and Linux/macOS x64 and arm64.

#### Scenario: A Windows consumer previews infrastructure
- **WHEN** the packed SDK is installed in a clean Windows x64 project
- **THEN** Pulumi launches the matching Windows provider executable without Unix-only shell wrappers

#### Scenario: A consumer lacks Go
- **WHEN** the SDK is used on a supported release target without Go installed
- **THEN** Pulumi can obtain and execute the published native provider binary

### Requirement: Runnable and secret-safe examples

TypeScript examples SHALL demonstrate infrastructure ownership, code deployment, secret configuration, explicit providers, default variables, custom-domain/DNS separation, supported import, credential rotation, and management operations. Examples SHALL not contain real credentials or silently execute live tests.

#### Scenario: An example is checked in CI
- **WHEN** examples are compiled and previewed against fixtures
- **THEN** they use the public SDK and require no production credentials

#### Scenario: A user follows a domain example
- **WHEN** the example explains domain verification
- **THEN** it distinguishes Convex attachment from separately managed DNS records

### Requirement: Typed code-deployment interface

The generated SDK SHALL expose `CodeDeployment` with typed target, secret key, workspace/source tracking, redeploy trigger, CLI settings, and `dryRunOnPreview` inputs. Outputs SHALL distinguish last-successful release metadata from preview-only validation results.

#### Scenario: Code depends on new infrastructure
- **WHEN** TypeScript code supplies a deployment name and deploy-key output to `CodeDeployment`
- **THEN** the program type-checks and Pulumi preserves those dependencies without running a subprocess in the consumer program

#### Scenario: Preview dry-run is configured
- **WHEN** a consumer sets `dryRunOnPreview: true`
- **THEN** generated API documentation explains its false default, known-input requirements, visible skips, and distinction from an actual deployment

### Requirement: Explicit code runtime prerequisites

SDK installation SHALL NOT install the Convex CLI implicitly. Code-deployment documentation SHALL describe the supported application-local CLI and Node.js versions, provider-host filesystem access, source tracking, and the distinction between cloud-deployment import and unsupported initial code-resource import.

#### Scenario: A remote runner executes the provider
- **WHEN** a consumer prepares a remote Pulumi execution environment for code deployment
- **THEN** instructions require the checked-out application, installed dependencies, compatible Node.js, and credentials on that runner rather than assuming the developer's filesystem is available

#### Scenario: Only the native provider is needed
- **WHEN** a consumer installs the SDK for management-only resources
- **THEN** the public package does not force an application-level Convex CLI dependency

### Requirement: Code-deployment workflow examples

Examples SHALL show source-triggered updates, explicit redeployment, code retention on delete, and both disabled and enabled preview validation. They SHALL document monorepo source inputs, preview skips, no-op behavior, and code/data rollback limitations.

#### Scenario: A first deployment is previewed
- **WHEN** an example enables validation while its new deployment key is still unknown
- **THEN** the example explains why validation is skipped instead of implying a successful build or provisioning a key during preview
