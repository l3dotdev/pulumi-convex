# management-api Specification

## Purpose

Provide authenticated, predictable access to the Convex Management API while keeping operation coverage and upstream contract limitations visible to maintainers and consumers.

## Requirements

### Requirement: Complete management operation accounting

The package SHALL account for every method-and-path operation in its pinned Management API contract, identifying its public resource, query, or operation surface, required credentials, verification evidence, and any access restriction. An unverified implementation SHALL NOT be labeled fully supported.

#### Scenario: Operation coverage is checked
- **WHEN** the pinned contract contains an operation without a coverage entry or public mapping
- **THEN** the coverage check fails and identifies the missing method and path

#### Scenario: Privileged endpoint is documented
- **WHEN** a consumer inspects the team-creation operation
- **THEN** documentation identifies its integration-only access restriction instead of presenting general team CRUD

### Requirement: Isolated provider authentication

The provider SHALL accept a secret access token from explicit configuration or `CONVEX_ACCESS_TOKEN`, with explicit configuration taking precedence. Each provider instance SHALL use its own credentials and endpoint without modifying process-wide configuration.

#### Scenario: Multiple providers use different credentials
- **WHEN** two provider instances perform concurrent requests with distinct tokens
- **THEN** each request uses the token and endpoint belonging to its provider instance

#### Scenario: Explicit token overrides the environment
- **WHEN** both an explicit token and `CONVEX_ACCESS_TOKEN` are configured
- **THEN** requests use the explicit token and neither value appears in diagnostics

### Requirement: Safe endpoint handling

The provider SHALL default to `https://api.convex.dev/v1` and send bearer authentication only to the configured endpoint. Non-HTTPS endpoints SHALL require explicit development opt-in. Redirects SHALL NOT forward credentials to another origin.

#### Scenario: Untrusted redirect is returned
- **WHEN** the configured API returns a redirect to a different origin
- **THEN** the provider does not send its authorization header to that origin

#### Scenario: Local fixture server is configured
- **WHEN** a loopback HTTP endpoint and explicit insecure-development opt-in are configured
- **THEN** the provider can use the fixture endpoint without changing production defaults

### Requirement: Actionable and secret-safe failures

The provider SHALL distinguish authentication, authorization, missing objects, validation, entitlement, throttling, and transient server failures when the response supplies that distinction. Errors SHALL identify the operation without exposing authorization headers, secret arguments, or raw secret-bearing response bodies.

#### Scenario: Authorization is denied during refresh
- **WHEN** a resource read returns an authorization failure
- **THEN** refresh fails with an access diagnostic rather than reporting that the resource was deleted

#### Scenario: A response contains a token secret
- **WHEN** a request fails after receiving a secret-bearing response
- **THEN** diagnostic output does not include the token or the raw response body

### Requirement: Bounded and operation-aware retries

The provider SHALL honor operation deadlines and cancellation. Retries SHALL be bounded and restricted to requests whose retry safety is established; non-idempotent creates and token minting SHALL NOT be automatically replayed after an ambiguous failure.

#### Scenario: A create response is lost
- **WHEN** a connection fails after a non-idempotent create request might have reached Convex
- **THEN** the provider reports the uncertain outcome without automatically issuing another create

#### Scenario: A safe read is throttled
- **WHEN** an idempotent read returns a retryable throttling response
- **THEN** the provider applies bounded backoff, respects valid retry guidance, and stops when canceled or timed out

### Requirement: Explicit pagination behavior

List functions SHALL expose available filters, page limits, and continuation cursors without silently discarding results. Missing and null optional query values SHALL be serialized according to the API contract.

#### Scenario: A page has additional results
- **WHEN** an operation with verified continuation request controls returns a continuation cursor
- **THEN** the function returns that cursor with the current page so the caller can retrieve subsequent results

#### Scenario: An optional selector is absent
- **WHEN** a caller omits an optional query selector
- **THEN** the provider omits it rather than sending a textual undefined or an unintended null

### Requirement: Verified continuation controls

A continuation field in a response SHALL NOT by itself establish a supported continuation request. When an operation exposes no verified continuation request control, the provider SHALL report unexpected incomplete pagination rather than inventing a request parameter or claiming complete results.

#### Scenario: An operation has no verified cursor input
- **WHEN** its response announces more results but its verified contract exposes no continuation request control
- **THEN** the provider reports the unsupported incomplete response without fabricating a request or claiming complete results

### Requirement: Verified handling of incomplete contracts

The provider SHALL preserve the pinned upstream contract separately from reviewed corrections. Missing request or response definitions SHALL require recorded verification before dependent resource outputs or lifecycle guarantees are released.

#### Scenario: A creation response lacks a declared body
- **WHEN** a future contract revision removes a required creation success-body schema
- **THEN** release validation requires verified response handling and identity evidence rather than treating an empty response as a fabricated object

#### Scenario: The upstream specification changes
- **WHEN** the pinned contract is refreshed
- **THEN** changes to operations, normalization, generated interfaces, and public mappings are reviewed together

### Requirement: Correct success status handling

The provider SHALL recognize each operation's declared success status rather than assuming all successes use HTTP 200. It SHALL decode declared 201 creation bodies and accept bodyless 204 responses without manufacturing JSON.

#### Scenario: A team token or custom role is created
- **WHEN** creation returns its declared HTTP 201 response
- **THEN** the provider decodes the declared token or role response and does not misreport a creation failure

#### Scenario: A deployment transfer succeeds
- **WHEN** transfer returns HTTP 204 with no body
- **THEN** the provider accepts success and reads the deployment's updated association
