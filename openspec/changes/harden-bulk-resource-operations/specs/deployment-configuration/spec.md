# Spec Delta

## ADDED Requirements

### Requirement: Coordinated project default-variable mutations

Default-variable writes through one provider SHALL be serialized per project, including creates, updates, deletes, and propagation submissions. Coordination SHALL preserve each resource's project/type/name ownership and SHALL NOT prevent other projects from progressing within shared request limits.

#### Scenario: Many variables target one project
- **WHEN** more than 50 default-variable resources mutate the same project through one provider
- **THEN** at most one default-variable mutation request for that project is in flight at a time

#### Scenario: Independent projects have pending writes
- **WHEN** one project's default-variable write is waiting for its response
- **THEN** another project's work can proceed within provider-wide limits without waiting for that project's write lock

### Requirement: Verified bounded default-variable batching

The provider SHALL aggregate compatible pending default-only creates and updates through the existing changes-array API only after recording upstream batching evidence. Aggregation SHALL be bounded by waiting time, entry count, and encoded size, and SHALL preserve independent resource identities and outcomes. Propagating mutations and deletes SHALL remain unbatched.

#### Scenario: Compatible default-only operations are pending
- **WHEN** multiple creates or updates for distinct tuples in one project are pending and aggregation is verified
- **THEN** the provider can send their changes in a bounded shared request and return a separate result for each resource

#### Scenario: Aggregation cannot be established safely
- **WHEN** batching evidence is insufficient or aggregation is disabled
- **THEN** resources still operate through coordinated individual writes without claiming verified batching support

#### Scenario: A batch is not full
- **WHEN** one eligible operation remains pending without enough peers to reach the batch entry limit
- **THEN** it is dispatched after a bounded wait without waiting for every stack resource to be registered

#### Scenario: A mutation is not eligible for aggregation
- **WHEN** a default-variable operation requests propagation or deletion
- **THEN** its write remains individual and preserves its exact tuple and propagation consent

### Requirement: Per-resource batch failure handling

A failed or ambiguous batch SHALL NOT be assumed atomic, rolled back, or uniformly successful. Each dispatched resource SHALL retain its own desired tuple and recovery outcome. Unsent canceled entries SHALL be excluded, while cancellation after batch dispatch SHALL NOT imply that an entry was withdrawn or committed peers were rolled back.

#### Scenario: Only part of an ambiguous batch is observable
- **WHEN** a batch returns HTTP 500 and authoritative reads confirm desired values for only some entries
- **THEN** confirmed default-only resources can complete independently and the remaining entries retain recoverable uncertainty without replaying the batch

#### Scenario: A queued batch member is canceled
- **WHEN** one entry is canceled before its batch is dispatched
- **THEN** that entry is omitted and other live entries can proceed without receiving its cancellation as their own result

#### Scenario: A batch response is lost
- **WHEN** a batch may have reached Convex but no valid success response is available
- **THEN** the provider does not automatically resubmit the batch or infer all entries failed

### Requirement: Default-only ambiguous outcome reconciliation

After an ambiguous default-only create or update, the provider SHALL attempt bounded exact-tuple reads within the caller's deadline without replaying the write. A complete read matching the requested value SHALL establish convergence for that default tuple only. Incomplete, absent, mismatching, or unauthorized observations SHALL NOT be treated as confirmed success.

#### Scenario: Convex applies a change and then returns HTTP 500
- **WHEN** a non-propagating upsert returns HTTP 500 but a complete exact-tuple read confirms its requested value
- **THEN** that resource completes with the known tuple identity and secret value without sending another mutation

#### Scenario: Visibility is delayed
- **WHEN** initial recovery reads do not confirm the requested default but it becomes authoritatively visible within the bounded recovery budget
- **THEN** the resource completes without replaying the mutation

#### Scenario: Recovery cannot confirm the outcome
- **WHEN** recovery is exhausted, canceled, forbidden, incomplete, or still observes a different value
- **THEN** the provider retains the known identity and appropriate partial recovery state rather than asserting success or issuing an automatic repeat write

### Requirement: Durable create and update recovery metadata

Ambiguous default-variable creates and updates SHALL retain their deterministic identity and sufficient secret-safe checkpoint metadata to reconcile the pending intent. Refresh and no-change reapply SHALL distinguish confirmed default metadata from unresolved mutation or propagation evidence. Recovery metadata SHALL NOT change tuple identities or weaken value secrecy.

#### Scenario: A create response is uncertain
- **WHEN** a default-variable create was dispatched and its outcome cannot be confirmed
- **THEN** the Pulumi checkpoint retains that tuple identity, secret pending intent, and unresolved recovery status for later reconciliation

#### Scenario: A checkpointed uncertain upsert is later confirmed
- **WHEN** refresh or a later apply authoritatively observes the requested default-only value
- **THEN** default recovery metadata is cleared without issuing a duplicate write

#### Scenario: A pending tuple is not yet visible
- **WHEN** refresh observes no matching tuple in an existing project while its checkpointed create or update remains uncertain
- **THEN** refresh preserves the unresolved identity rather than silently discarding pending evidence as an ordinary confirmed deletion

### Requirement: Propagation submission evidence is independent

For ambiguous creates and updates requesting propagation, the provider SHALL preserve unresolved submission evidence independently of the default's value. Matching values SHALL NOT prove rollout submission. Refresh and unchanged reapply SHALL NOT silently repeat an unresolved rollout; recovery SHALL require an explicit documented operator decision.

#### Scenario: A propagated upsert returns HTTP 500
- **WHEN** its default value becomes readable but rollout submission remains unobservable
- **THEN** the default's visibility does not convert the resource to confirmed propagation success or trigger another rollout

#### Scenario: An uncertain propagated resource is reapplied unchanged
- **WHEN** a checkpoint contains unresolved propagation evidence and the desired propagation policy is unchanged
- **THEN** the provider preserves the uncertainty and reports recovery guidance without resubmitting the rollout

#### Scenario: A successful submission has a failed verification read
- **WHEN** Convex returned a valid success response for propagation but a subsequent default read failed
- **THEN** metadata recovery preserves accepted submission evidence and does not submit the same rollout again

#### Scenario: The operator relinquishes unresolved propagation intent
- **WHEN** the operator explicitly disables propagation for a resource with unresolved submission evidence
- **THEN** the provider can reconcile it as a default-only resource without submitting or canceling a rollout, and documents that any earlier rollout may still execute

### Requirement: Bulk configuration lifecycle convergence

The provider SHALL support a single fixture-backed apply of at least 100 independent default-variable resources, followed by read-only refresh and mutation-free unchanged reapply, under enforced request limits. Recoverable applied-then-server-error outcomes SHALL converge without duplicate writes, while genuinely unconfirmed outcomes SHALL remain explicit failures.

#### Scenario: One hundred defaults are created under request limits
- **WHEN** a Pulumi program creates at least 100 distinct default-variable tuples against a controlled service with concurrency and pacing limits
- **THEN** one apply completes without exceeding those limits, all tuples retain individual secret outputs, and unchanged reapply sends no mutation

#### Scenario: Some committed writes receive server-error responses
- **WHEN** that service applies selected default-only changes before returning HTTP 500 and permits authoritative recovery reads
- **THEN** the same apply confirms those resources without repeating their changes or affecting unmanaged tuples
