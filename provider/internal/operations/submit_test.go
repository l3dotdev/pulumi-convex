package operations

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

func TestSubmitAllowsOneCataloguedActionAndNoReplay(t *testing.T) {
	token, endpoint, retries := "unit-fixture-token", "http://127.0.0.1:1/v1", 0
	client, err := management.New(management.Options{AccessToken: &token, Endpoint: &endpoint, InsecureDevelopment: true, MaxRetries: &retries})
	if err != nil {
		t.Fatal(err)
	}
	operation := "POST /deployments/{deployment_name}/validate_custom_domains"
	calls := 0
	call := func(context.Context, *api.Client) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	attempt := &Attempt{operation: operation}
	if attempt.Confirm() == nil {
		t.Fatal("receipt confirmed before submission")
	}
	if _, err := Submit[struct{}](t.Context(), nil, client, call); err == nil {
		t.Fatal("nil attempt accepted")
	}
	if _, err := Submit[struct{}](t.Context(), attempt, nil, call); err == nil {
		t.Fatal("nil client accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Submit[struct{}](ctx, attempt, client, call); err == nil || attempt.attempted {
		t.Fatal("cancelled call was submitted")
	}
	if _, err := Submit[struct{}](t.Context(), attempt, client, call); err != nil || !attempt.accepted || attempt.uncertain {
		t.Fatal("declared submission was not accepted")
	}
	if err := attempt.Confirm(); err != nil || !attempt.confirmed {
		t.Fatal("explicit post-acceptance confirmation failed")
	}
	if _, err := Submit[struct{}](t.Context(), attempt, client, call); err == nil || calls != 1 {
		t.Fatal("one receipt submitted twice")
	}
	for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable} {
		attempt := &Attempt{operation: operation}
		_, err := Submit[struct{}](t.Context(), attempt, client, func(context.Context, *api.Client) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"message":"operation-secret-sentinel"}`))}, nil
		})
		if err == nil || attempt.accepted || attempt.uncertain != (status == http.StatusServiceUnavailable) {
			t.Fatal("mutation rejection/uncertainty classification changed")
		}
	}
}
