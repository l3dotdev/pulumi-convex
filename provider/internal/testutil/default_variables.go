package testutil

import (
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

type DefaultVariableKey struct {
	Project int64
	Type    api.DeploymentType
	Name    string
}

// DefaultVariableBehavior deliberately models outcomes, not upstream guarantees.
// ApplyLimit nil applies every change; zero applies none before returning Status.
type DefaultVariableBehavior struct {
	Status               int
	ApplyLimit           *int
	LoseResponse         bool
	ReadStatus           int
	ReadStatusAfterWrite int
	HiddenReads          int
	HasMore              bool
}

type DefaultVariables struct {
	mu       sync.Mutex
	values   map[DefaultVariableKey]string
	changes  map[DefaultVariableKey]int
	requests int
	behavior DefaultVariableBehavior
}

func NewDefaultVariables(t testing.TB, fixture *API) *DefaultVariables {
	t.Helper()
	service := &DefaultVariables{
		values: map[DefaultVariableKey]string{}, changes: map[DefaultVariableKey]int{},
	}
	fixture.Handle(http.MethodPost, "/v1/projects/{project}/update_default_environment_variables", service.Write)
	fixture.Handle(http.MethodGet, "/v1/projects/{project}/list_default_environment_variables", service.Read)
	return service
}

func (s *DefaultVariables) SetBehavior(behavior DefaultVariableBehavior) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if behavior.ApplyLimit != nil {
		value := *behavior.ApplyLimit
		behavior.ApplyLimit = &value
	}
	s.behavior = behavior
}

func (s *DefaultVariables) Set(key DefaultVariableKey, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
}

func (s *DefaultVariables) Snapshot() (map[DefaultVariableKey]string, map[DefaultVariableKey]int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	values, changes := map[DefaultVariableKey]string{}, map[DefaultVariableKey]int{}
	for key, value := range s.values {
		values[key] = value
	}
	for key, count := range s.changes {
		changes[key] = count
	}
	return values, changes, s.requests
}

func (s *DefaultVariables) Write(w http.ResponseWriter, r *http.Request) {
	var body api.UpdateDefaultEnvironmentVariablesArgs
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	project, err := strconv.ParseInt(r.PathValue("project"), 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	behavior := s.behavior
	s.requests++
	for index, change := range body.Changes {
		key := DefaultVariableKey{project, change.DeploymentType, change.Name}
		s.changes[key]++
		if behavior.ApplyLimit != nil && index >= *behavior.ApplyLimit {
			continue
		}
		if change.Value.IsNull() {
			delete(s.values, key)
		} else {
			s.values[key] = change.Value.GetOrEmpty()
		}
	}
	if behavior.ReadStatusAfterWrite != 0 {
		s.behavior.ReadStatus = behavior.ReadStatusAfterWrite
	}
	s.mu.Unlock()
	if behavior.LoseResponse {
		// A dropped response after applying changes is intentionally ambiguous.
		connection, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = connection.Close()
		}
		return
	}
	if behavior.Status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(behavior.Status)
		_, _ = w.Write([]byte(`{"code":"InternalServerError","message":"fixture-value-secret"}`))
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *DefaultVariables) Read(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.behavior.ReadStatus != 0 {
		w.WriteHeader(s.behavior.ReadStatus)
		return
	}
	project, err := strconv.ParseInt(r.PathValue("project"), 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	items := []api.DefaultEnvironmentVariableResponse{}
	if s.behavior.HiddenReads > 0 {
		s.behavior.HiddenReads--
	} else {
		query := r.URL.Query()
		for key, value := range s.values {
			if key.Project == project && (!query.Has("name") || query.Get("name") == key.Name) &&
				(!query.Has("deploymentType") || query.Get("deploymentType") == string(key.Type)) {
				items = append(items, api.DefaultEnvironmentVariableResponse{
					Name: key.Name, Value: value, DeploymentTypes: []api.DeploymentType{key.Type},
				})
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(api.PaginatedDefaultEnvironmentVariablesResponse{
		Items: items, Pagination: api.PaginationMetadata{HasMore: s.behavior.HasMore},
	})
}
