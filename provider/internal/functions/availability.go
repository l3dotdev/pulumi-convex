package functions

import (
	"context"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type DeploymentClassInfo struct {
	Type      string `pulumi:"type"`
	Available bool   `pulumi:"available"`
}
type DeploymentClassesResult struct {
	Items []DeploymentClassInfo `pulumi:"items"`
}
type ListDeploymentClasses struct{}

func (fn *ListDeploymentClasses) Annotate(a infer.Annotator) {
	a.SetToken("index", "listDeploymentClasses")
	a.Describe(&fn, "Read deployment classes and their availability for the selected team. No pagination controls are declared.")
}

func (*ListDeploymentClasses) Invoke(ctx context.Context, request infer.FunctionRequest[TeamArgs]) (infer.FunctionResponse[DeploymentClassesResult], error) {
	team, err := teamID(ctx, request.Input)
	if err != nil {
		return infer.FunctionResponse[DeploymentClassesResult]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_deployment_classes", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeploymentClasses(ctx, team)
	}, func(remote api.ListDeploymentClassesResponse) (DeploymentClassesResult, error) {
		items, err := convertItems(remote.Items, func(item api.DeploymentClassMetadata) (DeploymentClassInfo, error) {
			return DeploymentClassInfo{Type: string(item.Type), Available: item.Available}, nil
		})
		return DeploymentClassesResult{Items: items}, err
	})
}

type DeploymentRegionInfo struct {
	Name        string `pulumi:"name"`
	DisplayName string `pulumi:"displayName"`
	Available   bool   `pulumi:"available"`
}
type DeploymentRegionsResult struct {
	Items []DeploymentRegionInfo `pulumi:"items"`
}
type ListDeploymentRegions struct{}

func (fn *ListDeploymentRegions) Annotate(a infer.Annotator) {
	a.SetToken("index", "listDeploymentRegions")
	a.Describe(&fn, "Read deployment regions, display names and availability for the selected team. No pagination controls are declared.")
}

func (*ListDeploymentRegions) Invoke(ctx context.Context, request infer.FunctionRequest[TeamArgs]) (infer.FunctionResponse[DeploymentRegionsResult], error) {
	team, err := teamID(ctx, request.Input)
	if err != nil {
		return infer.FunctionResponse[DeploymentRegionsResult]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_deployment_regions", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeploymentRegions(ctx, team)
	}, func(remote api.ListDeploymentRegionsResponse) (DeploymentRegionsResult, error) {
		items, err := convertItems(remote.Items, func(item api.DeploymentRegionMetadata) (DeploymentRegionInfo, error) {
			return DeploymentRegionInfo{Name: string(item.Name), DisplayName: item.DisplayName, Available: item.Available}, nil
		})
		return DeploymentRegionsResult{Items: items}, err
	})
}
