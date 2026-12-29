package code

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pulumi/pulumi-go-provider/infer"
)

func TestResourceContextIdentityAndLockCancellationGuards(t *testing.T) {
	t.Parallel()
	resource := NewCodeDeployment()
	state := CodeDeploymentState{CodeDeploymentArgs: CodeDeploymentArgs{DeploymentName: "cloud"}, LastAppliedFingerprint: new("confirmed")}
	if _, err := resource.Read(t.Context(), infer.ReadRequest[CodeDeploymentArgs, CodeDeploymentState]{ID: codeIdentity("cloud"), State: state}); err == nil || !strings.Contains(err.Error(), "configured") {
		t.Fatal("Read without explicit provider accepted")
	}
	unlock, err := targetLock(t.Context(), "lock-cancellation-fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := targetLock(canceled, "lock-cancellation-fixture"); err == nil {
		t.Fatal("same-target wait ignored cancellation")
	}
	for _, failure := range []*ExecutionError{
		{}, {Started: true}, {Canceled: true}, {Started: true, Canceled: true},
	} {
		if failure.Error() == "" || IsUncertainExecution(failure) != failure.Started {
			t.Fatal("execution error lost start/cancel uncertainty classification")
		}
	}
	for _, timeout := range []int{-1, 1801} {
		if _, _, err := resource.execute(t.Context(), CodeDeploymentArgs{TimeoutSeconds: timeout}, state, false); err == nil {
			t.Fatal("invalid direct execution timeout accepted")
		}
	}
	var partial infer.ResourceInitFailedError
	if failure := codeInitFailure(CodeDeploymentState{Outcome: new("succeeded")}); !errors.As(failure, &partial) || !strings.Contains(strings.Join(partial.Reasons, " "), "cleanup") {
		t.Fatal("confirmed push cleanup failure described as unconfirmed push")
	}
}
