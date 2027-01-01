# Bulk resource verification map

This maps every scenario in the `harden-bulk-resource-operations` deltas to
offline tests or reviewed contract evidence. It is a coverage inventory, not
live Convex verification or a replacement for running the complete verification
commands. No upstream quota or batch atomicity is claimed.

Paths below use:

- `M`: `provider/internal/management/`
- `R`: `provider/internal/resources/`
- `C`: `provider/internal/configuration/`
- `E`: `provider/tests/engine/`

## Management API

| Requirement / scenario                                             | Test or evidence                                                                                                                                                                                                                           |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Bounded admission: many resources become ready together            | `M/admission_test.go:TestAdmissionBurstPacingAndOpenBodies`; `E/bulk_default_variables_test.go:TestDefaultVariableEngineBulkHundredConverges`                                                                                              |
| Bounded admission: a response is still being consumed              | `M/admission_probe_test.go:TestAdmissionProbeBulkLimitsAndCanceledQueue` measures open bodies with a controlled clock                                                                                                                      |
| Bounded admission: requests retry under load                       | `M/admission_test.go:TestAdmissionReleasedDuringReadBackoff`                                                                                                                                                                               |
| Isolated configuration: independent providers use different limits | `M/client_test.go:TestConcurrentProviderIsolation`; `M/admission_test.go:TestAdmissionBodylessErrorsAndIsolation`; `C/config_test.go:TestReconfigurationUsesIndependentClientSnapshot`                                                     |
| Isolated configuration: a scheduling limit is invalid or unknown   | `C/config_test.go:TestInvalidConfigIsSafeAndDoesNotFallBack`, `TestConfigUnknownsNeverUseEnvironmentOrOldClient`, `TestConfigureDoesNotDiscoverCredentials`                                                                                |
| Cancellation: an operation is canceled while queued                | `M/admission_test.go:TestAdmissionMutationCancellationDispatchEvidence`; `M/admission_probe_test.go:TestAdmissionProbeBulkLimitsAndCanceledQueue`                                                                                          |
| Cancellation: queueing exhausts the operation deadline             | `M/admission_test.go:TestAdmissionRawRequestTimeoutIncludesQueue`, `TestAdmissionCooldownNeverShortensAndDeadlineWins`                                                                                                                     |
| Cooldown: one resource receives Retry-After guidance               | `M/admission_test.go:TestAdmissionSharedCooldownGuidance`, `TestAdmissionCooldownWakesAndExtendsWaiters`                                                                                                                                   |
| Cooldown: guidance exceeds a local retry delay bound               | `M/admission_test.go:TestAdmissionCooldownNeverShortensAndDeadlineWins`                                                                                                                                                                    |
| Cooldown: a write is throttled                                     | `M/admission_test.go:TestAdmissionThrottledMutationNeverReplays`                                                                                                                                                                           |
| Diagnostics: a default-variable write returns HTTP 500             | `M/response_test.go:TestSafeErrorClassification`; `R/default_variable_recovery_test.go:TestDefaultVariableUncertainCreateRetainsIdentityButUnsentDoesNot`                                                                                  |
| Diagnostics: work fails during admission or recovery               | `M/admission_test.go:TestAdmissionMutationCancellationDispatchEvidence`; `R/default_environment_variable_protocol_test.go:TestDefaultVariableProtocolUncertainWriteCheckpoint`; encrypted exports and diagnostics in the bulk engine cases |

## Deployment configuration

| Requirement / scenario                                               | Test or evidence                                                                                                                                                                                                         |
| -------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Coordination: many variables target one project                      | `M/default_variables_test.go:TestDefaultVariablesProjectSerializationAndProgress`; server timing in `E/bulk_default_variables_test.go:TestDefaultVariableEngineBulkHundredConverges`                                     |
| Coordination: independent projects have pending writes               | `M/default_variables_test.go:TestDefaultVariablesProjectSerializationAndProgress`                                                                                                                                        |
| Batching: compatible default-only operations are pending             | `M/default_variables_test.go:TestDefaultVariablesBatchCountAndTimedFlush`; [official-source batching evidence](../provider/api/evidence/default-variable-batching.md)                                                    |
| Batching: aggregation cannot be established safely                   | `M/client.go:DefaultVariableBatchingVerified` configuration gate; batch-size-1 fallback in `M/default_variables_test.go:TestDefaultVariablesBatchEligibilityAndDuplicateIntents`                                         |
| Batching: a batch is not full                                        | `M/default_variables_test.go:TestDefaultVariablesBatchCountAndTimedFlush` single-entry timed flush                                                                                                                       |
| Batching: a mutation is not eligible for aggregation                 | `M/default_variables_test.go:TestDefaultVariablesBatchEligibilityAndDuplicateIntents`; existing propagation lifecycle tests retain individual submissions                                                                |
| Batch failure: only part of an ambiguous batch is observable         | `R/default_variable_recovery_test.go:TestDefaultVariableBatchIndependentOutcomes`; `E/bulk_default_variables_test.go:TestDefaultVariableEngineBulkAmbiguousOutcomes`                                                     |
| Batch failure: a queued batch member is canceled                     | `M/default_variables_test.go:TestDefaultVariablesBatchCancellationIsolation` pre-dispatch case                                                                                                                           |
| Batch failure: a batch response is lost                              | `R/default_variable_recovery_test.go:TestDefaultVariableBatchIndependentOutcomes` lost-response case                                                                                                                     |
| Default recovery: Convex applies a change then returns HTTP 500      | `R/default_variable_recovery_test.go:TestDefaultVariableAmbiguousReadRecovery`, `TestDefaultVariableUpdateCommittedErrorRecovers`; committed-500 engine case                                                             |
| Default recovery: visibility is delayed                              | `R/default_variable_recovery_test.go:TestDefaultVariableAmbiguousReadRecovery` delayed case                                                                                                                              |
| Default recovery: recovery cannot confirm the outcome                | `R/default_variable_recovery_test.go:TestDefaultVariableAmbiguousReadRecovery`, `TestDefaultVariableRecoveryDeadlineAndCancellation`; partial-batch engine case                                                          |
| Durable metadata: a create response is uncertain                     | `R/default_environment_variable_protocol_test.go:TestDefaultVariableProtocolUncertainWriteCheckpoint`; encrypted partial identities in `E/bulk_default_variables_test.go:TestDefaultVariableEngineBulkAmbiguousOutcomes` |
| Durable metadata: a checkpointed uncertain upsert is later confirmed | `R/default_variable_recovery_test.go:TestDefaultVariablePendingRefreshAndReapply`; late-visibility engine refresh/reapply                                                                                                |
| Durable metadata: a pending tuple is not yet visible                 | `R/default_variable_recovery_test.go:TestDefaultVariablePendingRefreshAndReapply` absent-tuple case, distinct from confirmed missing parent                                                                              |
| Propagation: a propagated upsert returns HTTP 500                    | `R/default_variable_recovery_test.go:TestDefaultVariableUncertainPropagationNeverReplays`; `E/bulk_default_variables_test.go:TestDefaultVariableEnginePropagationRecoveryAcrossRestarts`                                 |
| Propagation: an uncertain propagated resource is reapplied unchanged | Same unit and engine tests verify no resubmission after refresh and a fresh provider process                                                                                                                             |
| Propagation: a successful submission has a failed verification read  | `R/default_variable_propagation_test.go:TestDefaultVariablePropagationSuccessfulSubmissionNotReplayedAfterReadFailure`; accepted-unread engine case                                                                      |
| Propagation: the operator relinquishes unresolved propagation intent | `R/default_variable_recovery_test.go:TestDefaultVariablePropagationAcknowledgementRequiresSavedTransition`; explicit acknowledgement engine case                                                                         |
| Bulk convergence: one hundred defaults are created under limits      | `E/bulk_default_variables_test.go:TestDefaultVariableEngineBulkHundredConverges`, with default batching and batch size 1                                                                                                 |
| Bulk convergence: committed writes receive server-error responses    | `E/bulk_default_variables_test.go:TestDefaultVariableEngineBulkAmbiguousOutcomes`; per-tuple submission counts prove no duplicate writes                                                                                 |

Additional regression coverage includes tuple reservations spanning verification
(`TestDefaultVariablesTupleTurnIncludesConfirmation`), encoded batch-size limits
and oversized individual-value fallback (`TestDefaultVariablesBatchBytesAndOversizedIndividual`),
and old-checkpoint compatibility (`TestDefaultVariableLegacyStateDoesNotInventPendingEvidence`).

## Verification commands and limits

Use `pnpm test`, `pnpm test:engine`, and `pnpm test:race` for the complete
behavioral checks; race testing requires CGO and a compatible C compiler.
Generation, contract accounting, SDK, lint, and formatting checks are documented
in [offline testing](testing.md). OpenSpec strict validation checks the delta
structure, not implementation correctness.

All fixtures deliberately distinguish bodyless accepted responses from ambiguous
sent mutations. They do not prove exactly-once asynchronous rollout execution,
cross-process coordination, or the absence of a late upstream commit. Failed
Delete RPCs cannot save newly discovered uncertainty as updated resource state;
operators must inspect outcomes before deliberately retrying destruction.
