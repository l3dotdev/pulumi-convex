package resources

import (
	"context"

	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type PreviewDeployKey struct{ keyResource }

type PreviewDeployKeyArgs struct {
	KeyOptions
	ProjectID string `pulumi:"projectId"`
}

type PreviewDeployKeyState struct {
	PreviewDeployKeyArgs
	KeyMetadata
	PreviewDeployKey *string `pulumi:"previewDeployKey,optional" provider:"secret"`
}

func (key *PreviewDeployKey) Annotate(a infer.Annotator) {
	a.SetToken("index", "PreviewDeployKey")
	a.Describe(&key, "An independently owned project preview-provisioning key, not a deployment-specific code key. Requires explicit supported non-OAuth credentialContext. Import v1/preview-key/<project-id>/<metadata-id> for metadata only; no usable secret can be recovered. Immutable changes replace; fixed same-name replacement is delete-before-create.")
}

func (args *PreviewDeployKeyArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.ProjectID, "Canonical decimal project scope. This key can provision previews; no preview deployment is created by this resource.")
}

func (state *PreviewDeployKeyState) Annotate(a infer.Annotator) {
	a.Describe(&state.PreviewDeployKey, "One-time secret preserved on refresh, absent on metadata-only import. Never use this project provisioning key as a CodeDeployment deployment-specific key.")
}

func (*PreviewDeployKey) WireDependencies(f infer.FieldSelector, _ *PreviewDeployKeyArgs, state *PreviewDeployKeyState) {
	f.OutputField(&state.MetadataID).NeverSecret()
	f.OutputField(&state.PreviewDeployKey).AlwaysSecret()
}

func (*PreviewDeployKey) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[PreviewDeployKeyArgs], error) {
	args, failures, err := infer.DefaultCheck[PreviewDeployKeyArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[PreviewDeployKeyArgs]{Inputs: args, Failures: failures}, err
	}
	failures = append(failures, checkKeyOptions(request.NewInputs, args.KeyOptions)...)
	if !request.NewInputs.Get("projectId").IsComputed() {
		if _, err := identity.ParseInteger(args.ProjectID); err != nil {
			failures = append(failures, p.CheckFailure{Property: "projectId", Reason: err.Error()})
		}
	}
	if runtime := configuration.FromContext(ctx); runtime != nil && runtime.Config().CredentialContext != nil {
		if err := requireOwnedKeyContext(ctx); err != nil {
			failures = append(failures, p.CheckFailure{Property: "", Reason: err.Error()})
		}
	}
	return infer.CheckResponse[PreviewDeployKeyArgs]{Inputs: args, Failures: failures}, nil
}

func (key *PreviewDeployKey) Create(ctx context.Context, request infer.CreateRequest[PreviewDeployKeyArgs]) (infer.CreateResponse[PreviewDeployKeyState], error) {
	state := PreviewDeployKeyState{PreviewDeployKeyArgs: request.Inputs}
	if request.DryRun {
		state.PreviewDeployKey = new(string)
		return infer.CreateResponse[PreviewDeployKeyState]{Output: state}, nil
	}
	id, record, secret, err := createKey(ctx, &key.keyResource, credentials.Scope{Kind: credentials.Preview, Value: request.Inputs.ProjectID},
		request.Inputs.KeyOptions, nil, string(request.Name))
	if id.MetadataID == "" {
		return infer.CreateResponse[PreviewDeployKeyState]{}, err
	}
	text, encodeErr := id.Encode()
	if encodeErr != nil {
		return infer.CreateResponse[PreviewDeployKeyState]{}, encodeErr
	}
	metadata, metadataErr := observedKeyMetadata(record)
	state.KeyMetadata = metadata
	state.PreviewDeployKey = secret
	if err == nil && metadataErr != nil {
		err = partialKey(metadataErr)
	}
	return infer.CreateResponse[PreviewDeployKeyState]{ID: text, Output: state}, err
}

func (*PreviewDeployKey) Read(ctx context.Context, request infer.ReadRequest[PreviewDeployKeyArgs, PreviewDeployKeyState]) (infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState], error) {
	id, err := credentials.Decode(credentials.Preview, request.ID)
	if err != nil {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, err
	}
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if isMissing(err) {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, err
	}
	record, found, err := credentials.Lookup(snapshot, id)
	if err != nil || !found {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, err
	}
	state := request.State
	args := request.Inputs
	if state.MetadataID == "" {
		args = PreviewDeployKeyArgs{ProjectID: id.Scope.Value, KeyOptions: KeyOptions{Name: &record.Name}}
	}
	args.ProjectID = id.Scope.Value
	if args.Name != nil {
		args.Name = &record.Name
	}
	metadata, err := observedKeyMetadata(record)
	if err != nil {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, err
	}
	if args.Expiration != nil {
		args.Expiration = &CredentialExpiration{Mode: ExpirationNever}
		if metadata.ExpiresAt != nil {
			args.Expiration = &CredentialExpiration{Mode: ExpirationAt, At: metadata.ExpiresAt}
		}
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: credentials.Scope{Kind: credentials.Preview, Value: state.ProjectID}, MetadataID: state.MetadataID}, state.PreviewDeployKey)
	if err != nil {
		return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{}, err
	}
	state = PreviewDeployKeyState{PreviewDeployKeyArgs: args, KeyMetadata: metadata}
	if value, known := prior.For(id); known {
		state.PreviewDeployKey = &value
	}
	return infer.ReadResponse[PreviewDeployKeyArgs, PreviewDeployKeyState]{ID: request.ID, Inputs: args, State: state}, nil
}

func (*PreviewDeployKey) Diff(_ context.Context, request infer.DiffRequest[PreviewDeployKeyArgs, PreviewDeployKeyState]) (infer.DiffResponse, error) {
	return keyDiff(request.Inputs.ProjectID != request.State.ProjectID, "projectId", request.Inputs.KeyOptions,
		request.State.KeyOptions, request.State.KeyMetadata, false), nil
}

func (key *PreviewDeployKey) Delete(ctx context.Context, request infer.DeleteRequest[PreviewDeployKeyState]) (infer.DeleteResponse, error) {
	id, err := credentials.Decode(credentials.Preview, request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: credentials.Scope{Kind: credentials.Preview, Value: request.State.ProjectID},
		MetadataID: request.State.MetadataID}, request.State.PreviewDeployKey)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	return infer.DeleteResponse{}, deleteKey(ctx, &key.keyResource, id, prior)
}
