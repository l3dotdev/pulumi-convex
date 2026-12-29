package resources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/pulumi/pulumi-go-provider/infer"
)

func TestKeyScopeLockCancellationAndIndependentScope(t *testing.T) {
	keys := &keyResource{}
	scope := credentials.Scope{Kind: credentials.Deploy, Value: "cloud"}
	release, err := keys.lock(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if _, err := keys.lock(ctx, scope); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("scope-lock wait ignored cancellation")
	}
	independent, err := keys.lock(t.Context(), credentials.Scope{Kind: credentials.Deploy, Value: "another-cloud"})
	if err != nil {
		t.Fatal(err)
	}
	independent()
	release()
	again, err := keys.lock(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func TestKeyHelpersAndDirectCallbacksFailWithoutRuntimeOrValidIdentity(t *testing.T) {
	if err := requireOwnedKeyContext(t.Context()); err == nil {
		t.Fatal("credential ownership context was not required")
	}
	deploy, preview := &DeployKey{}, &PreviewDeployKey{}
	if _, err := deploy.Create(t.Context(), infer.CreateRequest[DeployKeyArgs]{Inputs: DeployKeyArgs{DeploymentName: "cloud"}}); err == nil {
		t.Fatal("unconfigured provider minted key")
	}
	if _, err := preview.Create(t.Context(), infer.CreateRequest[PreviewDeployKeyArgs]{Inputs: PreviewDeployKeyArgs{ProjectID: "1"}}); err == nil {
		t.Fatal("unconfigured provider minted preview key")
	}
	if _, err := deploy.Read(t.Context(), infer.ReadRequest[DeployKeyArgs, DeployKeyState]{ID: "malformed"}); err == nil {
		t.Fatal("malformed deploy-key import accepted")
	}
	if _, err := preview.Read(t.Context(), infer.ReadRequest[PreviewDeployKeyArgs, PreviewDeployKeyState]{ID: "malformed"}); err == nil {
		t.Fatal("malformed preview-key import accepted")
	}
	if _, err := deploy.Delete(t.Context(), infer.DeleteRequest[DeployKeyState]{ID: "malformed"}); err == nil {
		t.Fatal("malformed deploy-key deletion accepted")
	}
	if _, err := preview.Delete(t.Context(), infer.DeleteRequest[PreviewDeployKeyState]{ID: "malformed"}); err == nil {
		t.Fatal("malformed preview-key deletion accepted")
	}
	value := "retained-secret"
	id := credentials.Identity{Scope: credentials.Scope{Kind: credentials.Deploy, Value: "cloud"}, MetadataID: "1"}
	if _, err := retainedKey(id, credentials.Identity{}, &value); err == nil {
		t.Fatal("unverified state transferred a prior credential")
	}
	if _, err := observedKeyMetadata(credentials.Metadata{ID: "1", CreationTime: 1 << 53}); err == nil {
		t.Fatal("unsafe credential timestamp accepted")
	}
	expiration := int64(1 << 53)
	if _, err := observedKeyMetadata(credentials.Metadata{ID: "1", ExpiresAt: &expiration}); err == nil {
		t.Fatal("unsafe credential expiration accepted")
	}
}
