package operations

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestRestrictedTeamCreationTyped201ContractOnly(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusOK, http.StatusForbidden} {
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.Method != http.MethodPost || r.URL.Path != "/v1/teams/create_team" || r.URL.RawQuery != "" {
				t.Error("restricted contract used alternate path or method")
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body) != 2 || body["name"] != "Reviewed team" || body["defaultRegion"] != "aws-eu-west-1" {
				t.Error("restricted contract fabricated request fields")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"id":9223372036854775807,"name":"Reviewed team","slug":"reviewed","suspended":false,"referralCode":"ref","defaultRegion":"aws-eu-west-1"}`))
		}))
		runtime := configuration.New(func(string) string { return "" })
		err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
			"accessToken": property.New("fixture-only"), "endpoint": property.New(server.URL + "/v1"),
			"insecureDevelopment": property.New(true), "maxRetries": property.New(float64(0)),
		})})
		if err != nil {
			server.Close()
			t.Fatal(err)
		}
		args := TeamCreationArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: "fixture"}, Name: "Reviewed team", DefaultRegion: "aws-eu-west-1", AcknowledgeRestrictedAccess: true}
		state, attempt := new(TeamCreationState), &Attempt{operation: "POST /teams/create_team"}
		err = executeTeamCreationContract(runtime.Context(t.Context()), args, state, attempt)
		server.Close()
		if calls != 1 {
			t.Fatal("typed contract replayed restricted mutation")
		}
		if status == http.StatusCreated {
			if err != nil || !attempt.confirmed || state.Team == nil || state.Team.ID != "9223372036854775807" || state.Team.Suspended || *state.Team.DefaultRegion != "aws-eu-west-1" {
				t.Fatal("typed 201 response lost exact team metadata")
			}
		} else if err == nil || state.Team != nil {
			t.Fatal("non-201 restricted contract fabricated team creation")
		}
	}
}
