# Spec Delta

## ADDED Requirements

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
