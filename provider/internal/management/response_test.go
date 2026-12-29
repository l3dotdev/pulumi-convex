package management

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

func fixtureResponse(t *testing.T, status int, body string) *http.Response {
	t.Helper()
	response := &http.Response{
		StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)),
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func TestDeclared201Responses(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		switch r.URL.Path {
		case "/v1/teams/create_team":
			_, _ = io.WriteString(w, `{"id":5,"name":"fixture","slug":"fixture","suspended":false,"referralCode":"fixture"}`)
		case "/v1/teams/5/create_access_token":
			_, _ = io.WriteString(w, `{"accessToken":"one-time-secret","tokenType":"teamToken"}`)
		case "/v1/teams/5/create_custom_role":
			_, _ = io.WriteString(w, `{"id":9,"teamId":5,"name":"fixture","statements":[],"createTime":100}`)
		default:
			t.Error("unregistered contract fixture")
		}
	}))
	defer server.Close()
	client, err := New(Options{AccessToken: ptr("bootstrap"), Endpoint: ptr(server.URL + "/v1"), InsecureDevelopment: true})
	if err != nil {
		t.Fatal(err)
	}
	response, requestErr := client.API.CreateTeam(context.Background(), api.CreateTeamJSONRequestBody{})
	team, err := Decode[api.TeamResponse]("POST /teams/create_team", response, requestErr)
	if response != nil {
		_ = response.Body.Close()
	}
	if err != nil || team.ID != 5 {
		t.Fatalf("201 team: %v", err)
	}
	response, requestErr = client.API.CreateTeamAccessToken(context.Background(), 5, api.CreateTeamAccessTokenJSONRequestBody{})
	token, err := Decode[api.CreateTeamAccessTokenResponse]("POST /teams/{team_id}/create_access_token", response, requestErr)
	if response != nil {
		_ = response.Body.Close()
	}
	if err != nil || token.AccessToken != "one-time-secret" {
		t.Fatalf("201 token: %v", err)
	}
	response, requestErr = client.API.CreateCustomRole(context.Background(), 5, api.CreateCustomRoleJSONRequestBody{})
	role, err := Decode[api.CustomRoleResponse]("POST /teams/{team_id}/create_custom_role", response, requestErr)
	if response != nil {
		_ = response.Body.Close()
	}
	if err != nil || role.ID != 9 {
		t.Fatalf("201 role: %v", err)
	}
}

func TestBodylessStatuses(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		key    string
		status int
	}{
		{"POST /deployments/{deployment_name}/transfer", 204},
		{"POST /projects/{project_id}/delete", 200},
		{"PATCH /deployments/{deployment_name}", 200},
	} {
		response := fixtureResponse(t, fixture.status, "")
		_, err := Decode[struct{}](fixture.key, response, nil)
		_ = response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode[struct{}](fixture.key, &http.Response{StatusCode: fixture.status}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTransfer204OverHTTP(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/deployments/fixture-cloud/transfer" {
			t.Error("unexpected transfer request")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := New(Options{AccessToken: ptr("bootstrap"), Endpoint: ptr(server.URL + "/v1"), InsecureDevelopment: true})
	if err != nil {
		t.Fatal(err)
	}
	response, requestErr := client.API.TransferDeployment(context.Background(), "fixture-cloud", api.TransferDeploymentJSONRequestBody{})
	_, err = Decode[struct{}]("POST /deployments/{deployment_name}/transfer", response, requestErr)
	if response != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestTyped200AndContractFailures(t *testing.T) {
	t.Parallel()
	key := "GET /projects/{project_id}"
	response := fixtureResponse(t, 200,
		`{"id":9223372036854775807,"teamId":4,"teamSlug":"fixture","tags":[],"name":"fixture","slug":"fixture","createTime":100}`)
	project, err := Decode[api.ProjectResponse](key, response, nil)
	_ = response.Body.Close()
	if err != nil || project.ID != 9223372036854775807 {
		t.Fatalf("typed 200: %v", err)
	}
	response = fixtureResponse(t, 200,
		`{"id":0,"teamId":0,"teamSlug":"fixture","tags":[],"name":"fixture","slug":"fixture","createTime":100}`)
	zeroID, err := Decode[api.ProjectResponse](key, response, nil)
	_ = response.Body.Close()
	if err != nil || zeroID.ID != 0 || zeroID.TeamID != 0 {
		t.Fatalf("explicit zero ID rejected despite the pinned minimum: %v", err)
	}
	for _, body := range []string{"", "null", "{", "{}", `{"id":"secret-sentinel"}`,
		`{"id":null,"teamId":4,"name":"x","slug":"x","createTime":100}`,
		strings.Repeat("x", MaxSuccessBytes+1),
	} {
		response := fixtureResponse(t, 200, body)
		_, err := Decode[api.ProjectResponse](key, response, nil)
		_ = response.Body.Close()
		assertFailure(t, err, Contract, false)
		if strings.Contains(err.Error(), "secret-sentinel") {
			t.Fatal("raw decode error leaked secret")
		}
	}
	response = fixtureResponse(t, 200, "{}")
	_, err = Decode[api.TeamResponse]("POST /teams/create_team", response, nil)
	_ = response.Body.Close()
	assertFailure(t, err, Contract, true)
	response = fixtureResponse(t, 201, "{}")
	_, err = Decode[api.CreateTeamAccessTokenResponse]("POST /teams/{team_id}/create_access_token", response, nil)
	_ = response.Body.Close()
	assertFailure(t, err, Contract, true)
	response = fixtureResponse(t, 200, "{}")
	response.Header.Set("Content-Type", "text/plain")
	_, err = Decode[api.ProjectResponse](key, response, nil)
	_ = response.Body.Close()
	assertFailure(t, err, Contract, false)
}

func TestSafeErrorClassification(t *testing.T) {
	t.Parallel()
	for status, kind := range map[int]FailureKind{
		400: Validation, 401: Authentication, 402: Entitlement, 403: Authorization,
		404: Missing, 410: Missing, 409: Validation, 422: Validation,
		429: Throttled, 500: Transient, 503: Transient, 302: Contract,
	} {
		response := fixtureResponse(t, status, `{"code":"sentinel-secret","message":"sentinel-secret","accessToken":"sentinel-secret"}`)
		_, err := Decode[api.ProjectResponse]("GET /projects/{project_id}", response, nil)
		_ = response.Body.Close()
		assertFailure(t, err, kind, false)
		if strings.Contains(err.Error(), "sentinel-secret") {
			t.Fatal("secret-bearing error body leaked")
		}
	}
	response := fixtureResponse(t, 403, `{"code":"Forbidden","message":"sentinel-secret"}`)
	_, err := Decode[api.ProjectResponse]("GET /projects/{project_id}", response, nil)
	_ = response.Body.Close()
	if !strings.Contains(err.Error(), "[Forbidden]") {
		t.Fatal("reviewed error code omitted")
	}
}

type countingBody struct {
	read   int
	closed bool
}

func (b *countingBody) Read(buffer []byte) (int, error) {
	for i := range buffer {
		buffer[i] = 'x'
	}
	b.read += len(buffer)
	return len(buffer), nil
}
func (b *countingBody) Close() error { b.closed = true; return nil }

func TestErrorBodiesAreBoundedAndClosed(t *testing.T) {
	t.Parallel()
	body := &countingBody{}
	_, err := Decode[struct{}]("POST /projects/{project_id}/delete", &http.Response{StatusCode: 503, Body: body}, nil)
	assertFailure(t, err, Transient, true)
	if !body.closed || body.read > MaxErrorBytes {
		t.Fatalf("unbounded/unclosed error read: %d bytes, closed=%v", body.read, body.closed)
	}
}

func TestTransportFailuresDoNotLeak(t *testing.T) {
	t.Parallel()
	for _, input := range []error{errors.New("sentinel-secret"), context.Canceled, context.DeadlineExceeded} {
		_, err := Decode[struct{}]("POST /deployments/{deployment_name}/mint_ai_gateway_jwt", nil, input)
		var failure *Failure
		if !errors.As(err, &failure) || !failure.Uncertain || strings.Contains(err.Error(), "sentinel-secret") {
			t.Fatalf("unsafe failure: %v", err)
		}
		if (errors.Is(input, context.Canceled) || errors.Is(input, context.DeadlineExceeded)) && !errors.Is(err, input) {
			t.Fatal("cancellation cause lost")
		}
	}
	_, err := Decode[struct{}]("sentinel-secret", nil, nil)
	if err == nil || strings.Contains(err.Error(), "sentinel-secret") {
		t.Fatal("unknown operation key leaked")
	}
}

func assertFailure(t *testing.T, err error, kind FailureKind, uncertain bool) {
	t.Helper()
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != kind || failure.Uncertain != uncertain {
		t.Fatalf("expected %s uncertain=%v, got %v", kind, uncertain, err)
	}
}
