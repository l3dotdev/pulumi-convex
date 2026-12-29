package functions

import (
	"encoding/json"
	"errors"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type KeyManagerKind string

func (KeyManagerKind) Values() []infer.EnumValue[KeyManagerKind] {
	return []infer.EnumValue[KeyManagerKind]{{Name: "Vercel", Value: "vercel"}, {Name: "Agent", Value: "agent"}, {Name: "OAuthApp", Value: "oauthApp"}}
}

type KeyManagerInfo struct {
	Kind     KeyManagerKind `pulumi:"kind"`
	OAuthApp *string        `pulumi:"oauthApp,optional"`
}

type DeployKeyInfo struct {
	MetadataID     string          `pulumi:"metadataId"`
	Name           string          `pulumi:"name"`
	CreationTime   float64         `pulumi:"creationTime"`
	LastUsedTime   *float64        `pulumi:"lastUsedTime,optional"`
	ExpiresAt      *float64        `pulumi:"expiresAt,optional"`
	CreatorID      *string         `pulumi:"creatorId,optional"`
	ManagedBy      *KeyManagerInfo `pulumi:"managedBy,optional"`
	AllowedActions []string        `pulumi:"allowedActions"`
}

func (info *DeployKeyInfo) Annotate(a infer.Annotator) {
	a.Describe(&info.MetadataID, "Stable metadata ID, not a usable key or a documented revocation selector. Listing never mints or recovers a secret.")
	a.Describe(&info.ManagedBy, "Declared integration variant (vercel, agent, or oauthApp); absent for unmanaged/unspecified metadata.")
}

func deployKeyInfo(remote api.PlatformDeployKeyResponse) (DeployKeyInfo, error) {
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return DeployKeyInfo{}, err
	}
	created, err := identity.SafeTimestamp(remote.CreationTime)
	if err != nil {
		return DeployKeyInfo{}, err
	}
	last, err := publicTime(management.OptionalQuery(remote.LastUsedTime))
	if err != nil {
		return DeployKeyInfo{}, err
	}
	expiry, err := publicTime(management.OptionalQuery(remote.ExpiresAt))
	if err != nil {
		return DeployKeyInfo{}, err
	}
	creator, err := publicID(management.OptionalQuery(remote.Creator))
	if err != nil {
		return DeployKeyInfo{}, err
	}
	manager, err := keyManagerInfo(management.OptionalQuery(remote.ManagedBy))
	if err != nil {
		return DeployKeyInfo{}, err
	}
	actions := make([]string, len(remote.AllowedActions))
	for index, action := range remote.AllowedActions {
		actions[index] = string(action)
	}
	return DeployKeyInfo{MetadataID: id, Name: remote.Name, CreationTime: created, LastUsedTime: last, ExpiresAt: expiry, CreatorID: creator, ManagedBy: manager, AllowedActions: actions}, nil
}

func keyManagerInfo(remote *api.ManagedBy) (*KeyManagerInfo, error) {
	if remote == nil {
		return nil, nil
	}
	data, err := remote.MarshalJSON()
	if err != nil {
		return nil, errors.New("cannot decode key manager metadata")
	}
	var kind string
	if json.Unmarshal(data, &kind) == nil && (kind == "vercel" || kind == "agent") {
		return &KeyManagerInfo{Kind: KeyManagerKind(kind)}, nil
	}
	var app struct {
		OAuthApp *string `json:"oauthApp"`
	}
	if json.Unmarshal(data, &app) == nil && app.OAuthApp != nil {
		return &KeyManagerInfo{Kind: "oauthApp", OAuthApp: app.OAuthApp}, nil
	}
	return nil, errors.New("unsupported key manager response variant")
}

type AccessTokenInfo struct {
	MetadataID   string   `pulumi:"metadataId"`
	Name         string   `pulumi:"name"`
	CreationTime float64  `pulumi:"creationTime"`
	LastUsedTime *float64 `pulumi:"lastUsedTime,optional"`
	ExpiresAt    *float64 `pulumi:"expiresAt,optional"`
	SSOTeamID    *string  `pulumi:"ssoTeamId,optional"`
	CreatorID    *string  `pulumi:"creatorId,optional"`
}

func (info *AccessTokenInfo) Annotate(a infer.Annotator) {
	a.Describe(&info.MetadataID, "Visible token metadata ID, not secret material. Results are user/member-scoped and do not establish global absence or deletion ownership.")
	a.Describe(&info.SSOTeamID, "Personal-token SSO team association when present. Never inferred for team tokens.")
	a.Describe(&info.CreatorID, "Team-token creator member ID when present. Never inferred for personal tokens.")
}

func accessTokenInfo(id int64, name string, creation int64, last, expiry *int64) (AccessTokenInfo, error) {
	text, err := identity.FormatInteger(id)
	if err != nil {
		return AccessTokenInfo{}, err
	}
	created, err := identity.SafeTimestamp(creation)
	if err != nil {
		return AccessTokenInfo{}, err
	}
	lastUsed, err := publicTime(last)
	if err != nil {
		return AccessTokenInfo{}, err
	}
	expires, err := publicTime(expiry)
	if err != nil {
		return AccessTokenInfo{}, err
	}
	return AccessTokenInfo{MetadataID: text, Name: name, CreationTime: created, LastUsedTime: lastUsed, ExpiresAt: expires}, nil
}

func personalTokenInfo(remote api.PersonalAccessTokenResponse) (AccessTokenInfo, error) {
	info, err := accessTokenInfo(remote.ID, remote.Name, remote.CreationTime, management.OptionalQuery(remote.LastUsedTime), management.OptionalQuery(remote.ExpiresAt))
	if err != nil {
		return AccessTokenInfo{}, err
	}
	info.SSOTeamID, err = publicID(management.OptionalQuery(remote.SsoTeamID))
	return info, err
}

func teamTokenInfo(remote api.TeamAccessTokenResponse) (AccessTokenInfo, error) {
	info, err := accessTokenInfo(remote.ID, remote.Name, remote.CreationTime, management.OptionalQuery(remote.LastUsedTime), management.OptionalQuery(remote.ExpiresAt))
	if err != nil {
		return AccessTokenInfo{}, err
	}
	info.CreatorID, err = publicID(management.OptionalQuery(remote.Creator))
	return info, err
}

type TokenDetailsType string

func (TokenDetailsType) Values() []infer.EnumValue[TokenDetailsType] {
	return []infer.EnumValue[TokenDetailsType]{{Name: "TeamToken", Value: "teamToken"}, {Name: "ProjectToken", Value: "projectToken"}}
}

type TokenDetailsInfo struct {
	Type       TokenDetailsType `pulumi:"type"`
	MetadataID string           `pulumi:"metadataId"`
	Name       string           `pulumi:"name"`
	CreateTime float64          `pulumi:"createTime"`
	TeamID     *string          `pulumi:"teamId,optional"`
	ProjectID  *string          `pulumi:"projectId,optional"`
}

func (info *TokenDetailsInfo) Annotate(a infer.Annotator) {
	a.Describe(&info.Type, "Declared teamToken/projectToken result discriminator; not proof of credential origin, OAuth independence, or universal PAT support.")
	a.Describe(&info.TeamID, "Present only for teamToken.")
	a.Describe(&info.ProjectID, "Present only for projectToken.")
}

func tokenDetailsInfo(remote api.PlatformTokenDetailsResponse) (TokenDetailsInfo, error) {
	data, err := remote.MarshalJSON()
	if err != nil {
		return TokenDetailsInfo{}, errors.New("cannot decode token details")
	}
	var header struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &header) != nil {
		return TokenDetailsInfo{}, errors.New("cannot decode token details discriminator")
	}
	var id, scope, created int64
	var name string
	switch header.Type {
	case "teamToken":
		value, err := remote.AsPlatformTokenDetailsResponse0()
		if err != nil {
			return TokenDetailsInfo{}, errors.New("cannot decode team-token details")
		}
		id, scope, created, name = value.ID, value.TeamID, value.CreateTime, value.Name
	case "projectToken":
		value, err := remote.AsPlatformTokenDetailsResponse1()
		if err != nil {
			return TokenDetailsInfo{}, errors.New("cannot decode project-token details")
		}
		id, scope, created, name = value.ID, value.ProjectID, value.CreateTime, value.Name
	default:
		return TokenDetailsInfo{}, errors.New("unsupported token-details response variant; this is not a universal credential validation endpoint")
	}
	metadata, err := identity.FormatInteger(id)
	if err != nil {
		return TokenDetailsInfo{}, err
	}
	owner, err := identity.FormatInteger(scope)
	if err != nil {
		return TokenDetailsInfo{}, err
	}
	timestamp, err := identity.SafeTimestamp(created)
	if err != nil {
		return TokenDetailsInfo{}, err
	}
	result := TokenDetailsInfo{Type: TokenDetailsType(header.Type), MetadataID: metadata, Name: name, CreateTime: timestamp}
	if header.Type == "teamToken" {
		result.TeamID = &owner
	} else {
		result.ProjectID = &owner
	}
	return result, nil
}
