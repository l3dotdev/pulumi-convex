package functions

import (
	"encoding/json"
	"errors"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/resources"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type ProjectInfo struct {
	ProjectID               string   `pulumi:"projectId"`
	Name                    string   `pulumi:"name"`
	Slug                    string   `pulumi:"slug"`
	TeamID                  string   `pulumi:"teamId"`
	TeamSlug                string   `pulumi:"teamSlug"`
	CreateTime              float64  `pulumi:"createTime"`
	Tags                    []string `pulumi:"tags"`
	ProdDeploymentName      *string  `pulumi:"prodDeploymentName,optional"`
	DevDeploymentName       *string  `pulumi:"devDeploymentName,optional"`
	ProdDeploymentReference *string  `pulumi:"prodDeploymentReference,optional"`
	DevDeploymentReference  *string  `pulumi:"devDeploymentReference,optional"`
}

func projectInfo(remote api.ProjectResponse) (ProjectInfo, error) {
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return ProjectInfo{}, err
	}
	team, err := identity.FormatInteger(remote.TeamID)
	if err != nil {
		return ProjectInfo{}, err
	}
	created, err := identity.SafeTimestamp(remote.CreateTime)
	if err != nil {
		return ProjectInfo{}, err
	}
	return ProjectInfo{ProjectID: id, TeamID: team, Name: remote.Name, Slug: remote.Slug, TeamSlug: remote.TeamSlug, CreateTime: created, Tags: remote.Tags,
		ProdDeploymentName: management.OptionalQuery(remote.ProdDeploymentName), DevDeploymentName: management.OptionalQuery(remote.DevDeploymentName),
		ProdDeploymentReference: management.OptionalQuery(remote.ProdDeploymentReference), DevDeploymentReference: management.OptionalQuery(remote.DevDeploymentReference)}, nil
}

type DeploymentKind string

func (DeploymentKind) Values() []infer.EnumValue[DeploymentKind] {
	return []infer.EnumValue[DeploymentKind]{{Name: "Cloud", Value: "cloud"}, {Name: "Local", Value: "local"}}
}

// Exactly one variant payload is present. Local records have no fabricated cloud
// URL, reference, ID, or hosting region.
type DeploymentInfo struct {
	Kind              DeploymentKind           `pulumi:"kind"`
	Name              string                   `pulumi:"name"`
	ProjectID         string                   `pulumi:"projectId"`
	CreateTime        float64                  `pulumi:"createTime"`
	DeploymentType    resources.DeploymentType `pulumi:"deploymentType"`
	CreatorID         *string                  `pulumi:"creatorId,optional"`
	PreviewIdentifier *string                  `pulumi:"previewIdentifier,optional"`
	Cloud             *CloudDeploymentInfo     `pulumi:"cloud,optional"`
	Local             *LocalDeploymentInfo     `pulumi:"local,optional"`
}

func (info *DeploymentInfo) Annotate(a infer.Annotator) {
	a.Describe(&info.Kind, "Discriminator: cloud has only a cloud payload; local has only a local payload. Local records are discovery-only, not cloud resource imports.")
	a.Describe(&info.Cloud, "Present only for kind cloud. URLs/settings are authoritative API values, not guessed defaults.")
	a.Describe(&info.Local, "Present only for kind local. Local visibility can be restricted to the requesting member.")
}

type CloudDeploymentInfo struct {
	DeploymentID              string   `pulumi:"deploymentId"`
	Region                    string   `pulumi:"region"`
	IsDefault                 bool     `pulumi:"isDefault"`
	Reference                 string   `pulumi:"reference"`
	DeploymentURL             string   `pulumi:"deploymentUrl"`
	Class                     string   `pulumi:"class"`
	LastDeployTime            *float64 `pulumi:"lastDeployTime,optional"`
	ExpiresAt                 *float64 `pulumi:"expiresAt,optional"`
	DashboardEditConfirmation *bool    `pulumi:"dashboardEditConfirmation,optional"`
	SendLogsToClient          *bool    `pulumi:"sendLogsToClient,optional"`
}

type LocalDeploymentInfo struct {
	Port       int    `pulumi:"port"`
	DeviceName string `pulumi:"deviceName"`
	IsActive   bool   `pulumi:"isActive"`
}

func deploymentInfo(remote api.PlatformDeploymentResponse) (DeploymentInfo, error) {
	data, err := remote.MarshalJSON()
	if err != nil {
		return DeploymentInfo{}, errors.New("cannot decode deployment variant")
	}
	var header struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(data, &header) != nil {
		return DeploymentInfo{}, errors.New("cannot decode deployment discriminator")
	}
	switch header.Kind {
	case "cloud":
		cloud, err := remote.AsPlatformDeploymentResponse0()
		if err != nil {
			return DeploymentInfo{}, errors.New("cannot decode cloud deployment")
		}
		project, err := identity.FormatInteger(cloud.ProjectID)
		if err != nil {
			return DeploymentInfo{}, err
		}
		id, err := identity.FormatInteger(cloud.ID)
		if err != nil {
			return DeploymentInfo{}, err
		}
		created, err := identity.SafeTimestamp(cloud.CreateTime)
		if err != nil {
			return DeploymentInfo{}, err
		}
		creator, err := publicID(management.OptionalQuery(cloud.Creator))
		if err != nil {
			return DeploymentInfo{}, err
		}
		last, err := publicTime(management.OptionalQuery(cloud.LastDeployTime))
		if err != nil {
			return DeploymentInfo{}, err
		}
		expiry, err := publicTime(management.OptionalQuery(cloud.ExpiresAt))
		if err != nil {
			return DeploymentInfo{}, err
		}
		return DeploymentInfo{Kind: "cloud", Name: cloud.Name, ProjectID: project, CreateTime: created, DeploymentType: resources.DeploymentType(cloud.DeploymentType),
			CreatorID: creator, PreviewIdentifier: management.OptionalQuery(cloud.PreviewIdentifier),
			Cloud: &CloudDeploymentInfo{DeploymentID: id, Region: string(cloud.Region), IsDefault: cloud.IsDefault, Reference: cloud.Reference,
				DeploymentURL: cloud.DeploymentURL, Class: cloud.Class, LastDeployTime: last, ExpiresAt: expiry,
				DashboardEditConfirmation: management.OptionalQuery(cloud.DashboardEditConfirmation), SendLogsToClient: management.OptionalQuery(cloud.SendLogsToClient)}}, nil
	case "local":
		local, err := remote.AsPlatformDeploymentResponse1()
		if err != nil {
			return DeploymentInfo{}, errors.New("cannot decode local deployment")
		}
		project, err := identity.FormatInteger(local.ProjectID)
		if err != nil {
			return DeploymentInfo{}, err
		}
		creator, err := identity.FormatInteger(local.Creator)
		if err != nil {
			return DeploymentInfo{}, err
		}
		created, err := identity.SafeTimestamp(local.CreateTime)
		if err != nil {
			return DeploymentInfo{}, err
		}
		return DeploymentInfo{Kind: "local", Name: local.Name, ProjectID: project, CreateTime: created, DeploymentType: resources.DeploymentType(local.DeploymentType),
			CreatorID: &creator, PreviewIdentifier: management.OptionalQuery(local.PreviewIdentifier),
			Local: &LocalDeploymentInfo{Port: int(local.Port), DeviceName: local.DeviceName, IsActive: local.IsActive}}, nil
	default:
		return DeploymentInfo{}, errors.New("unsupported deployment kind; refusing to infer a cloud deployment")
	}
}

type DeletedProjectInfo struct {
	ProjectID        string  `pulumi:"projectId"`
	Name             string  `pulumi:"name"`
	Slug             string  `pulumi:"slug"`
	DeletedAt        float64 `pulumi:"deletedAt"`
	RecoverableUntil float64 `pulumi:"recoverableUntil"`
}

func deletedProjectInfo(remote api.DeletedProject) (DeletedProjectInfo, error) {
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return DeletedProjectInfo{}, err
	}
	deleted, err := identity.SafeTimestamp(remote.DeletedAt)
	if err != nil {
		return DeletedProjectInfo{}, err
	}
	until, err := identity.SafeTimestamp(remote.RecoverableUntil)
	if err != nil {
		return DeletedProjectInfo{}, err
	}
	return DeletedProjectInfo{ProjectID: id, Name: remote.Name, Slug: remote.Slug, DeletedAt: deleted, RecoverableUntil: until}, nil
}

type DeletedDeploymentInfo struct {
	DeploymentID        string                   `pulumi:"deploymentId"`
	Name                string                   `pulumi:"name"`
	DeploymentType      resources.DeploymentType `pulumi:"deploymentType"`
	Reference           string                   `pulumi:"reference"`
	IsDefault           bool                     `pulumi:"isDefault"`
	CreatorID           *string                  `pulumi:"creatorId,optional"`
	DeletedAt           float64                  `pulumi:"deletedAt"`
	RecoverableUntil    float64                  `pulumi:"recoverableUntil"`
	UnrecoverableReason *string                  `pulumi:"unrecoverableReason,optional"`
}

func deletedDeploymentInfo(remote api.DeletedDeployment) (DeletedDeploymentInfo, error) {
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return DeletedDeploymentInfo{}, err
	}
	creator, err := publicID(management.OptionalQuery(remote.Creator))
	if err != nil {
		return DeletedDeploymentInfo{}, err
	}
	deleted, err := identity.SafeTimestamp(remote.DeletedAt)
	if err != nil {
		return DeletedDeploymentInfo{}, err
	}
	until, err := identity.SafeTimestamp(remote.RecoverableUntil)
	if err != nil {
		return DeletedDeploymentInfo{}, err
	}
	var reason *string
	if value := management.OptionalQuery(remote.UnrecoverableReason); value != nil {
		reason = new(string(*value))
	}
	return DeletedDeploymentInfo{DeploymentID: id, Name: remote.Name, DeploymentType: resources.DeploymentType(remote.DeploymentType), Reference: remote.Reference,
		IsDefault: remote.IsDefault, CreatorID: creator, DeletedAt: deleted, RecoverableUntil: until, UnrecoverableReason: reason}, nil
}
