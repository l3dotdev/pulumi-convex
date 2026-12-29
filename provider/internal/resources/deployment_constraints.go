package resources

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

var (
	deploymentReferencePattern = regexp.MustCompile(`^[a-z0-9/-]{3,100}$`)
	deploymentNamePattern      = regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9]+$`)
)

func validateReference(reference string) error {
	if !deploymentReferencePattern.MatchString(reference) || deploymentNamePattern.MatchString(reference) ||
		len(reference) >= 6 && reference[:6] == "local-" ||
		slices.Contains([]string{"prod", "dev", "cloud", "local", "default", "name", "new", "existing", "deployment", "preview"}, reference) {
		return errors.New("reference must be 3–100 lowercase letters, digits, hyphens, or slashes; reserved words, local- prefixes, and deployment-name formats are not allowed")
	}
	return nil
}

func desiredDefault(args DeploymentArgs) bool {
	if args.DeploymentType != Development && args.DeploymentType != Production {
		return false
	}
	if args.IsDefault != nil {
		return *args.IsDefault
	}
	return args.Reference == nil
}

func requiresDeleteBeforeReplace(args DeploymentArgs, state DeploymentState) bool {
	// An explicitly retained reference is project-unique. An omitted reference
	// is generated anew, so non-default deployments can coexist.
	sameReference := args.Reference != nil && equalOptional(args.Reference, state.Reference)
	sameDefault := state.IsDefault != nil && *state.IsDefault && desiredDefault(args) &&
		args.DeploymentType == state.DeploymentType
	return sameReference || sameDefault
}

func validateTypeChange(args DeploymentArgs, state DeploymentState) error {
	if args.DeploymentType != "" && args.DeploymentType != state.DeploymentType &&
		state.IsDefault != nil && *state.IsDefault && args.IsDefault == nil {
		return errors.New("changing the type of a default deployment requires explicit isDefault; choose its post-update default status")
	}
	if args.DeploymentType != "" && args.IsDefault != nil && *args.IsDefault && args.DeploymentType != Development && args.DeploymentType != Production {
		return errors.New("only dev/prod deployments can be default")
	}
	return nil
}

// checkDeploymentUniqueness uses only the unpaginated authoritative project list.
// Dev defaults are member-scoped: without verified caller membership identity we
// do not infer that another member's default conflicts. Convex remains the final
// authority for concurrency, member scope, and all default uniqueness rules.
func checkDeploymentUniqueness(ctx context.Context, client *management.Client, projectID int64, args DeploymentArgs, ownName string) error {
	checkReference := args.Reference != nil && *args.Reference != ""
	checkProductionDefault := args.DeploymentType == Production && desiredDefault(args)
	if !checkReference && !checkProductionDefault {
		return nil
	}
	list, err := management.Call[[]api.PlatformDeploymentResponse](ctx, client, "GET /projects/{project_id}/list_deployments",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.ListDeployments(ctx, projectID, nil)
		})
	if err != nil {
		return err
	}
	for _, item := range list {
		cloud, err := item.AsPlatformDeploymentResponse0()
		if err != nil {
			return errors.New("cannot decode deployment uniqueness metadata")
		}
		if string(cloud.Kind) != "cloud" {
			continue
		}
		if cloud.ProjectID != projectID {
			return errors.New("project deployment listing returned a different project association")
		}
		if cloud.Name == ownName {
			continue
		}
		if checkReference && cloud.Reference == *args.Reference {
			return errors.New("deployment reference conflicts with another cloud deployment in the project; choose a unique reference rather than taking over or deleting the other deployment")
		}
		if checkProductionDefault && cloud.DeploymentType == api.DeploymentTypeProd && cloud.IsDefault {
			return errors.New("another default production deployment already exists in the project; explicitly change its ownership/default status before this operation")
		}
	}
	return nil
}
