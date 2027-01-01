package testutil

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDefaultVariableFixtureAmbiguousOutcomes(t *testing.T) {
	for _, applied := range []int{0, 1, 2} {
		t.Run(string(rune('0'+applied)), func(t *testing.T) {
			service := NewDefaultVariables(t, NewAPI(t))
			service.SetBehavior(DefaultVariableBehavior{Status: 500, ApplyLimit: &applied})
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", bytes.NewBufferString(
				`{"changes":[{"name":"A","deploymentType":"prod","value":"one"},{"name":"B","deploymentType":"dev","value":"two"}]}`))
			request.SetPathValue("project", "1")
			response := httptest.NewRecorder()
			service.Write(response, request)
			values, changes, requests := service.Snapshot()
			if response.Code != 500 || len(values) != applied || len(changes) != 2 || requests != 1 {
				t.Fatal("fixture confused request count, tuple changes, or partial application")
			}
		})
	}
}

func TestDefaultVariableFixtureLostResponse(t *testing.T) {
	fixture := NewAPI(t)
	service := NewDefaultVariables(t, fixture)
	service.SetBehavior(DefaultVariableBehavior{LoseResponse: true})
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		fixture.URL()+"/projects/1/update_default_environment_variables",
		bytes.NewBufferString(`{"changes":[{"name":"A","deploymentType":"prod","value":"one"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := fixture.Client().Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	values, changes, requests := service.Snapshot()
	if err == nil || len(values) != 1 || len(changes) != 1 || requests != 1 {
		t.Fatal("lost response did not preserve its committed fixture outcome")
	}
}
