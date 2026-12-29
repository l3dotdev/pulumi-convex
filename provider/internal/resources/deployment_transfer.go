package resources

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

func verifyTransferTeam(ctx context.Context, client *management.Client, source, destination string) (int64, error) {
	sourceID, err := identity.ParseInteger(source)
	if err != nil {
		return 0, err
	}
	destinationID, err := identity.ParseInteger(destination)
	if err != nil {
		return 0, err
	}
	sourceProject, err := getProject(ctx, client, sourceID)
	if err != nil {
		return 0, err
	}
	destinationProject, err := getProject(ctx, client, destinationID)
	if err != nil {
		return 0, err
	}
	if _, err := identity.FormatInteger(sourceProject.TeamID); err != nil {
		return 0, err
	}
	if _, err := identity.FormatInteger(destinationProject.TeamID); err != nil {
		return 0, err
	}
	if sourceProject.TeamID != destinationProject.TeamID {
		return 0, errors.New("deployment transfer is limited to projects in the same team; cross-team moves never fall back to deletion or replacement")
	}
	return destinationID, nil
}

func transferDeployment(ctx context.Context, client *management.Client, name string, destination int64) error {
	_, err := management.Call[struct{}](ctx, client, "POST /deployments/{deployment_name}/transfer",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.TransferDeployment(ctx, name, api.PlatformTransferDeploymentArgs{DestinationProjectID: destination})
		})
	return err
}
