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

### Requirement: Bounded shared request admission

Each configured provider SHALL bound concurrent Management API requests and pace request starts using validated configuration with conservative nonzero defaults. Admission SHALL cover resource operations, invokes, reconciliation reads, and every retry attempt without changing operation-specific replay safety.

#### Scenario: Many resources become ready together
- **WHEN** more than 50 independent resource operations request Management API access through one provider
- **THEN** requests are admitted within the configured concurrency and pacing limits rather than all being sent immediately

#### Scenario: A response is still being consumed
- **WHEN** an admitted request has returned headers but its response body remains open
- **THEN** it continues to count against the concurrency limit until the body is closed or the request terminates

#### Scenario: Requests retry under load
- **WHEN** a safe read retries while other resource operations are waiting
- **THEN** each retry passes through the same admission limits without retaining an active-request slot during backoff

### Requirement: Isolated scheduling configuration

Request scheduling SHALL be isolated per configured provider instance and endpoint. Concurrency and pacing inputs SHALL be validated without network access, preserved through SDK generation, and treated as unresolved during preview when their values are unknown.

#### Scenario: Independent providers use different limits
- **WHEN** two provider instances issue requests with different credentials, endpoints, and scheduling configuration
- **THEN** each uses its own limits and cooldown state without sharing authentication or changing process-wide configuration

#### Scenario: A scheduling limit is invalid or unknown
- **WHEN** a scheduling input is outside its documented range or is unknown during preview
- **THEN** invalid input is rejected locally and unknown input does not construct a fallback client or make network requests

### Requirement: Cancellation-aware admission

Admission waiting SHALL consume the logical operation's existing deadline and respond to cancellation. Work canceled before admission SHALL send no request and SHALL NOT be reported as a possibly committed mutation. Cancellation after dispatch SHALL preserve existing uncertain-outcome handling.

#### Scenario: An operation is canceled while queued
- **WHEN** an operation is canceled before request admission
- **THEN** it exits promptly without sending a request, leaking a permit, or claiming remote mutation uncertainty

#### Scenario: Queueing exhausts the operation deadline
- **WHEN** a logical operation's deadline expires while waiting for pacing, concurrency, or cooldown
- **THEN** the provider returns a deadline failure without resetting the deadline or dispatching the expired request

### Requirement: Shared throttling cooldown

An HTTP 429 response SHALL delay future admissions through that provider using valid Retry-After guidance or bounded jittered backoff when guidance is absent. The provider SHALL NOT shorten valid server guidance to retry early. Cooldown SHALL NOT by itself authorize mutation replay or cancel requests already in flight.

#### Scenario: One resource receives Retry-After guidance
- **WHEN** a request returns HTTP 429 with a valid future retry time
- **THEN** later request admissions through that provider wait until that time or exit on cancellation or timeout

#### Scenario: Server guidance exceeds a local retry delay bound
- **WHEN** valid Retry-After guidance is longer than the configured retry delay maximum
- **THEN** no future request is admitted early merely to fit that maximum, and individual operations can time out without sending

#### Scenario: A write is throttled
- **WHEN** a mutation returns HTTP 429
- **THEN** it contributes to shared cooldown but is not automatically replayed without an independently established retry policy

### Requirement: Accurate bulk-operation diagnostics

Bulk-operation diagnostics SHALL preserve the distinction between HTTP throttling and server failures, and between unsent work and uncertain sent mutations. Scheduling and recovery diagnostics SHALL NOT expose credentials, environment-variable values, raw request bodies, or raw response bodies.

#### Scenario: A default-variable write returns HTTP 500
- **WHEN** a write returns InternalServerError without authoritative evidence of its outcome
- **THEN** the provider reports a server failure with uncertainty rather than claiming proven rate limiting or guaranteed rollback

#### Scenario: Work fails while admission or recovery is active
- **WHEN** scheduling, cancellation, or reconciliation produces a diagnostic
- **THEN** the diagnostic identifies the safe failure category without including secret-bearing inputs or response content
