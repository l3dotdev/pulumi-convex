package operations_test

import (
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestRestrictedTeamCreationProtocolAcknowledgmentNeverUnlocksExecution(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server, urn := membershipServer(t, fixture, "personalAccessToken"), membershipURN("TeamCreation")
	inputs := property.NewMap(map[string]property.Value{
		"executionKey": property.New("reviewed-one"), "name": property.New("Team"),
		"defaultRegion": property.New("aws-eu-west-1"), "acknowledgeRestrictedAccess": property.New(true),
	})
	for _, invalid := range []property.Map{
		inputs.Set("acknowledgeRestrictedAccess", property.New(false)), inputs.Set("name", property.New(" ")), inputs.Set("defaultRegion", property.New("unknown")),
	} {
		checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: invalid})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatal("restricted acknowledgment/arguments not validated")
		}
	}
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("restricted surface cannot be planned")
	}
	if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	created, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
	if err == nil || !strings.Contains(err.Error(), "restricted/unverified") || created.ID != "" || len(fixture.Records()) != 0 {
		t.Fatal("acknowledgment bypassed restricted integration guard or fabricated receipt")
	}
}
