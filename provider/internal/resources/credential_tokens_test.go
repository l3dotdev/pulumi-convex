package resources

import (
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/pulumi/pulumi-go-provider/infer"
)

func TestPersonalTokenCallbacksRejectUnconfiguredOrMalformedState(t *testing.T) {
	if requirePersonalTokenContext(t.Context()) == nil {
		t.Fatal("unconfigured personal-token context accepted")
	}
	token := &PersonalAccessToken{}
	if _, err := token.Create(t.Context(), infer.CreateRequest[PersonalAccessTokenArgs]{}); err == nil {
		t.Fatal("unconfigured provider minted a personal token")
	}
	for _, id := range []string{"bad", "01", "-1", "9223372036854775808", "0"} {
		if _, err := token.Read(t.Context(), infer.ReadRequest[PersonalAccessTokenArgs, PersonalAccessTokenState]{ID: id}); err == nil {
			t.Fatal("unconfigured/malformed personal-token read succeeded")
		}
		if _, err := token.Delete(t.Context(), infer.DeleteRequest[PersonalAccessTokenState]{ID: id}); err == nil {
			t.Fatal("unconfigured/malformed personal-token deletion succeeded")
		}
	}
	for _, record := range []credentials.Metadata{{CreationTime: 1 << 53}, {LastUsedTime: new(int64(1 << 53))}} {
		if _, err := accessTokenMetadata(record); err == nil {
			t.Fatal("token metadata timestamp exceeded JavaScript safe range")
		}
	}
}

func TestTeamTokenCallbacksRejectUnconfiguredAndMalformedState(t *testing.T) {
	if requireTeamTokenContext(t.Context(), true) == nil {
		t.Fatal("unconfigured team-token creation context accepted")
	}
	token := &TeamAccessToken{}
	if _, err := token.Create(t.Context(), infer.CreateRequest[TeamAccessTokenArgs]{}); err == nil {
		t.Fatal("unresolved team-token scope accepted")
	}
	if _, err := token.Create(t.Context(), infer.CreateRequest[TeamAccessTokenArgs]{Inputs: TeamAccessTokenArgs{TeamID: new("1")}}); err == nil {
		t.Fatal("unconfigured provider minted team token")
	}
	for _, id := range []string{"malformed", "v1/team-token/1/0"} {
		if _, err := token.Read(t.Context(), infer.ReadRequest[TeamAccessTokenArgs, TeamAccessTokenState]{ID: id}); err == nil {
			t.Fatal("unconfigured/malformed team-token read succeeded")
		}
		if _, err := token.Delete(t.Context(), infer.DeleteRequest[TeamAccessTokenState]{ID: id}); err == nil {
			t.Fatal("unconfigured/malformed team-token deletion succeeded")
		}
	}
}
