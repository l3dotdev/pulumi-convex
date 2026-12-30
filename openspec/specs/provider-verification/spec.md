# provider-verification Specification

## Purpose

Make correctness, safe lifecycle behavior, generated-contract consistency, package usability, and code quality verifiable before the Convex provider is released.

## Requirements

### Requirement: Comprehensive offline verification

The default verification suite SHALL run without Convex credentials, reject unexpected external network requests, and cover validation, diffs, replacements, IDs, pagination, settings, HTTP/CLI contracts, source fingerprints, cancellation, errors, and secret handling.

#### Scenario: A test accidentally contacts production
- **WHEN** an offline test attempts a request outside its allowed fixture endpoints
- **THEN** the test fails rather than calling Convex

#### Scenario: A lifecycle branch lacks coverage
- **WHEN** a managed resource changes its documented validation, update, or replacement behavior
- **THEN** tests demonstrate the changed branch and its expected outcome before the change passes verification

### Requirement: Real provider protocol and engine tests

Tests SHALL exercise the real provider protocol and run actual Pulumi engine lifecycles against a local fake API and controlled CLI runner. Consumer SDK mocks alone SHALL NOT qualify as provider lifecycle verification.

#### Scenario: A resource lifecycle is verified
- **WHEN** the engine suite tests a reconciled resource
- **THEN** it covers create, unchanged reapply, supported update or replacement, refresh, import where supported, and destroy

#### Scenario: An operation lifecycle is verified
- **WHEN** the engine suite tests an operation resource
- **THEN** it verifies mutation-free preview, one checkpointed execution, no replay on refresh, explicit rerun, and no inverse mutation on deletion

#### Scenario: A code release lifecycle is verified
- **WHEN** the engine suite tests a code-deployment resource
- **THEN** it covers source-triggered apply, unchanged reapply, explicit redeploy, both preview policies, refresh without CLI execution, import rejection, and code retention on deletion

### Requirement: Preview and secret regression checks

Verification SHALL assert that preview does not activate code/schema changes or mutate infrastructure, permissions, env values, or integrations. Explicit CLI dry-run evaluation and isolated local generation SHALL be tested separately. Unknowns and secret classification SHALL be preserved across protocol, subprocess, and SDK boundaries.

#### Scenario: A preview creates a dependent graph
- **WHEN** project, deployment, credential, and operation resources have unresolved dependencies
- **THEN** preview succeeds without any remote mutation

#### Scenario: An error includes secret-bearing context
- **WHEN** fixture responses and inputs contain known sentinel secrets
- **THEN** captured diagnostics contain none of those secret values

#### Scenario: Optional CLI dry-run uses remote evaluation
- **WHEN** an enabled known-input code preview executes its supported CLI evaluation requests against fixtures
- **THEN** verification permits those evaluation requests but fails on live activation, infrastructure/provisioning changes, or mutation of the caller's checkout

#### Scenario: Code preview inputs are unknown
- **WHEN** preview enables CLI validation but its key or target is unresolved
- **THEN** tests verify a visible skipped result with no CLI execution, dependency creation, or fallback identity

### Requirement: CLI process and compatibility verification

Tests SHALL verify installed CLI resolution, supported Node/CLI versions, arguments, environment isolation, noninteractive execution, redaction, exit failures, deadlines, and process-tree cleanup. Dry-run support SHALL require version-specific evidence of suppressed provisioning paths, not merely recognition of a dry-run flag.

#### Scenario: A CLI version cannot guarantee guarded dry-run
- **WHEN** an installed CLI lacks verified suppression of AuthKit or other prohibited preview effects
- **THEN** compatibility tests require safe rejection before subprocess execution

#### Scenario: A deployment key is leaked by the CLI
- **WHEN** a process fixture emits a sentinel key on stdout or stderr
- **THEN** the log capture test confirms that the key is redacted before any Pulumi diagnostic is emitted

### Requirement: Workspace and source fingerprint verification

Tests SHALL cover monorepo imports, deterministic source tracking, manifest/lockfile/CLI changes, generated-file exclusions, secret-derived metadata, and plan/apply source consistency. They SHALL verify that codegen and temporary credentials do not alter the checked-out application.

#### Scenario: A saved plan no longer matches the workspace
- **WHEN** source inputs change between plan and apply
- **THEN** verification confirms apply fails before pushing rather than deploying the unreviewed snapshot

#### Scenario: Generated bindings change during validation
- **WHEN** a dry-run writes generated bindings in its execution workspace
- **THEN** tests confirm checkout preservation and absence of a generated-output redeployment loop

### Requirement: Controlled live acceptance tests

Live acceptance tests SHALL require explicit enablement, credentials, a dedicated test team, and unique run ownership. They SHALL record created resources for cleanup, bound polling and execution time, and preserve diagnostics needed to remediate uncertain outcomes.

#### Scenario: Live testing is not enabled
- **WHEN** ordinary local or pull-request verification runs without acceptance opt-in
- **THEN** no Convex infrastructure is created and live tests are reported as not run

#### Scenario: A live test fails partway through
- **WHEN** an acceptance test has created resources before failing
- **THEN** cleanup attempts only run-owned objects and reports any objects requiring manual attention

#### Scenario: Code deployment is accepted
- **WHEN** explicitly enabled code acceptance deploys a small app to a run-owned backend
- **THEN** it verifies behavior by invoking a deployed function and checks that optional dry-run leaves previously deployed behavior and integration settings unchanged

### Requirement: Privileged acceptance is isolated

Token, membership, role, recovery, and restricted integration acceptance tests SHALL be separated from the normal acceptance subset and require their own explicit authorization. Unavailable restricted credentials SHALL be reported as unverified coverage, not a successful live test.

#### Scenario: Integration approval is unavailable
- **WHEN** release verification cannot run restricted team creation
- **THEN** the report identifies the restriction and does not claim live verification of that operation

### Requirement: Go and TypeScript quality gates

Handwritten TypeScript SHALL pass Oxlint, TypeScript type checking, and Prettier checks without an ESLint requirement. Go SHALL pass formatting, vet, configured golangci-lint checks, and tests. Generated code SHALL be checked for reproducibility and compilation under documented exclusions.

#### Scenario: A TypeScript lint violation is introduced
- **WHEN** handwritten SDK support code, tests, or examples violate the Oxlint configuration
- **THEN** verification fails with the corresponding lint diagnostic

#### Scenario: Generated code is excluded from style rules
- **WHEN** generated files are exempted from handwritten-code lint rules
- **THEN** CI still verifies their reproducible generation and successful compilation

### Requirement: Deterministic generation and coverage gates

CI SHALL verify pinned API normalization, client generation, schema generation, SDK generation, operation accounting, and documented test coverage thresholds. Generated changes and missing operation mappings SHALL fail verification instead of being silently accepted.

#### Scenario: Upstream operation mapping is stale
- **WHEN** the pinned API gains an operation without a public mapping and verification status
- **THEN** CI identifies the uncovered operation and fails the operation-accounting check

### Requirement: Cross-platform package validation

Release checks SHALL test clean packed-package installation, plugin acquisition, and representative management/CLI engine execution on supported platforms, including pnpm consumers. Checks SHALL not depend on repository-local generated files or symlink-only package resolution.

#### Scenario: A packed package omits a required file
- **WHEN** an isolated consumer attempts to import or use the packed SDK
- **THEN** packaging verification fails before publication

#### Scenario: A matching plugin cannot be acquired
- **WHEN** release metadata points to a missing or mismatched provider binary
- **THEN** the plugin-installation check fails rather than relying on a developer's cached plugin

### Requirement: Honest release evidence

A release SHALL include an operation support matrix, verified contract exceptions, test results, and documented limitations. Failed required checks SHALL block release, and skipped live tests SHALL remain distinguishable from passing tests.

#### Scenario: Ordinary and live checks have different outcomes
- **WHEN** offline checks pass but live credentials were unavailable
- **THEN** release evidence records the offline pass and the live tests as not run, without asserting a comprehensive live pass
