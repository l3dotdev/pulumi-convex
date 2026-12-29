package functions

import (
	"encoding/json"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/oapi-codegen/nullable"
)

func TestCredentialConvertersFailClosedOnUnsafeIDsAndTimes(t *testing.T) {
	for _, remote := range []api.PlatformDeployKeyResponse{
		{ID: -1}, {CreationTime: 1 << 53}, {LastUsedTime: nullable.NewNullableWithValue(int64(1 << 53))},
		{ExpiresAt: nullable.NewNullableWithValue(int64(1 << 53))}, {Creator: nullable.NewNullableWithValue(int64(-1))},
	} {
		if _, err := deployKeyInfo(remote); err == nil {
			t.Fatal("unsafe deploy-key metadata accepted")
		}
	}
	for _, remote := range []api.PersonalAccessTokenResponse{
		{ID: -1}, {CreationTime: 1 << 53}, {LastUsedTime: nullable.NewNullableWithValue(int64(1 << 53))},
		{ExpiresAt: nullable.NewNullableWithValue(int64(1 << 53))}, {SsoTeamID: nullable.NewNullableWithValue(int64(-1))},
	} {
		if _, err := personalTokenInfo(remote); err == nil {
			t.Fatal("unsafe personal-token metadata accepted")
		}
	}
	for _, remote := range []api.TeamAccessTokenResponse{{ID: -1}, {Creator: nullable.NewNullableWithValue(int64(-1))}} {
		if _, err := teamTokenInfo(remote); err == nil {
			t.Fatal("unsafe team-token metadata accepted")
		}
	}
	for _, remote := range []api.CustomRoleResponse{{ID: -1}, {TeamID: -1}, {CreateTime: 1 << 53}, {Creator: nullable.NewNullableWithValue(int64(-1))},
		{Statements: []api.RoleStatement{{Effect: "unknown"}}}} {
		if _, err := customRoleInfo(remote); err == nil {
			t.Fatal("unsafe role metadata accepted")
		}
	}
	for _, remote := range []api.PlatformCustomDomainResponse{{CreationTime: 1 << 53}, {VerificationTime: nullable.NewNullableWithValue(int64(1 << 53))}} {
		if _, err := customDomainInfo(remote); err == nil {
			t.Fatal("unsafe domain timestamp accepted")
		}
	}
}

func TestCredentialManagerAndDetailVariants(t *testing.T) {
	for _, test := range []struct{ raw, kind string }{
		{`"vercel"`, "vercel"}, {`"agent"`, "agent"}, {`{"oauthApp":"app"}`, "oauthApp"}, {`null`, ""}, {`"unknown"`, ""},
	} {
		var remote api.ManagedBy
		if err := json.Unmarshal([]byte(test.raw), &remote); err != nil {
			t.Fatal(err)
		}
		value, err := keyManagerInfo(&remote)
		if test.kind == "" {
			if err == nil {
				t.Fatal("unsupported manager metadata accepted")
			}
			continue
		}
		if err != nil || string(value.Kind) != test.kind {
			t.Fatal("declared key manager variant changed")
		}
	}
	for _, raw := range []string{
		`null`, `{"type":"unknown"}`, `{"type":"teamToken","id":"invalid"}`, `{"type":"projectToken","projectId":"invalid"}`,
		`{"type":"teamToken","id":-1}`, `{"type":"projectToken","projectId":-1}`, `{"type":"teamToken","createTime":9007199254740992}`,
	} {
		var remote api.PlatformTokenDetailsResponse
		if err := json.Unmarshal([]byte(raw), &remote); err != nil {
			t.Fatal(err)
		}
		if _, err := tokenDetailsInfo(remote); err == nil {
			t.Fatal("unsafe/undeclared token-details metadata accepted")
		}
	}
	if value, err := deployKeyInfo(api.PlatformDeployKeyResponse{}); err != nil || value.MetadataID != "0" || value.ManagedBy != nil || value.AllowedActions == nil {
		t.Fatal("zero-ID/unmanaged/empty-action metadata changed or fabricated a grant")
	}
}
