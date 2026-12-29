package acceptance

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

// TrackCredential immediately journals known metadata, including partial create
// outcomes. One-time secrets live only in the cleanup closure, never a receipt.
func (r *Run) TrackCredential(object Object, value *string) error {
	if r.config.scope != Credentials {
		return errors.New("credential tracking requires the separately authorized credential acceptance scope")
	}
	kinds := map[Kind]credentials.Kind{DeployKeyKind: credentials.Deploy, PreviewKeyKind: credentials.Preview, PersonalTokenKind: credentials.Personal, TeamTokenKind: credentials.Team}
	kind, ok := kinds[object.Kind]
	if !ok {
		return errors.New("credential tracking requires a credential metadata identity")
	}
	id, err := credentials.Decode(kind, object.ID)
	if err != nil {
		return err
	}
	if kind == credentials.Deploy || kind == credentials.Preview {
		parentKind := DeploymentKind
		if kind == credentials.Preview {
			parentKind = ProjectKind
		}
		r.mu.Lock()
		owned := false
		for _, entry := range r.entries {
			if entry.Kind == parentKind && entry.ID == id.Scope.Value && entry.Status == "pending" {
				owned = true
			}
		}
		r.mu.Unlock()
		if !owned {
			return errors.New("credential scope is not a recorded run-owned parent")
		}
	}
	var prior credentials.Secret
	if value != nil {
		prior, err = credentials.BindSecret(id, *value)
		if err != nil {
			// Preserve the known non-secret identity for manual remediation.
			return r.Track(object, nil)
		}
	}
	return r.Track(object, func(ctx context.Context, text string) error {
		if text != object.ID {
			return errors.New("refusing changed credential cleanup identity")
		}
		return deleteOwnedCredential(ctx, r.client, id, prior, credentials.Active{Secret: r.config.accessToken})
	})
}

func deleteOwnedCredential(ctx context.Context, client *management.Client, id credentials.Identity, prior credentials.Secret, active credentials.Active) error {
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if err != nil {
		var failure *management.Failure
		if (id.Scope.Kind == credentials.Deploy || id.Scope.Kind == credentials.Preview) && errors.As(err, &failure) && failure.Kind == management.Missing {
			return nil
		}
		return err
	}
	selector, absent, err := credentials.DeletionSelector(snapshot, id, prior, active)
	if err != nil || absent {
		return err
	}
	switch id.Scope.Kind {
	case credentials.Deploy:
		_, err = management.Call[struct{}](ctx, client, "POST /deployments/{deployment_name}/delete_deploy_key",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.DeleteDeployKey(ctx, id.Scope.Value, api.PlatformDeleteDeployKeyArgs{ID: selector.Value()})
			})
	case credentials.Preview:
		project, _ := identity.ParseInteger(id.Scope.Value)
		_, err = management.Call[struct{}](ctx, client, "POST /projects/{project_id}/delete_preview_deploy_key",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.DeletePreviewDeployKey(ctx, project, api.PlatformDeletePreviewDeployKeyArgs{ID: selector.Value()})
			})
	case credentials.Personal:
		_, err = management.Call[struct{}](ctx, client, "POST /delete_personal_access_token",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.DeletePersonalAccessToken(ctx, api.DeletePersonalAccessTokenArgs{ID: selector.Value()})
			})
	case credentials.Team:
		team, _ := identity.ParseInteger(id.Scope.Value)
		_, err = management.Call[struct{}](ctx, client, "POST /teams/{team_id}/delete_access_token",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.DeleteTeamAccessToken(ctx, team, api.DeleteTeamAccessTokenArgs{ID: selector.Value()})
			})
	default:
		return errors.New("unsupported credential cleanup family")
	}
	var failure *management.Failure
	if errors.As(err, &failure) && failure.Kind == management.Missing {
		return nil
	}
	return err
}
