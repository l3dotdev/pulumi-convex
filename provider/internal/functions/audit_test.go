package functions

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/oapi-codegen/nullable"
)

func TestTeamAndAuditConvertersRejectUnsafeMetadata(t *testing.T) {
	if _, err := teamMemberInfo(api.TeamMember{ID: -1}); err == nil {
		t.Fatal("negative member ID accepted")
	}
	roles := []api.TeamMemberCustomRole{{ID: -1}}
	if _, err := teamMemberInfo(api.TeamMember{CustomRoles: nullable.NewNullableWithValue(roles)}); err == nil {
		t.Fatal("negative attached role accepted")
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), 1.5, float64(1 << 53), -float64(1 << 53)} {
		if _, err := queryTimestamp(value); err == nil {
			t.Fatal("unsafe timestamp accepted")
		}
	}
	for _, value := range []float64{0, -1, 1<<53 - 1} {
		if result, err := queryTimestamp(value); err != nil || float64(result) != value {
			t.Fatal("exact timestamp boundary rejected")
		}
	}
	for _, remote := range []auditEventWire{{TeamID: -1}, {CreateTime: 1 << 53}, {Metadata: json.RawMessage(`invalid`)}} {
		if _, err := auditEventInfo(remote); err == nil {
			t.Fatal("invalid audit event metadata accepted")
		}
	}
	for _, raw := range []string{
		`null`, `{"kind":"unknown"}`, `{"kind":"member","member_id":"bad"}`, `{"kind":"member","member_id":-1}`,
		`{"kind":"token","token_id":"bad"}`, `{"kind":"token","token_id":-1}`, `{"kind":"token","token_id":0,"member_id":-1}`,
		`{"kind":"integration","client_id":1}`,
	} {
		var actor api.AuditLogActor
		if err := json.Unmarshal([]byte(raw), &actor); err != nil {
			t.Fatal(err)
		}
		if _, err := auditActorInfo(actor); err == nil {
			t.Fatal("unsafe audit actor metadata accepted")
		}
	}
}
