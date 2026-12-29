package testutil

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/oapi-codegen/nullable"
)

type Recoveries struct {
	Mu                                                                       sync.Mutex
	Project                                                                  api.ProjectResponse
	Cloud                                                                    api.PlatformDeploymentResponse0
	ProjectActive, DeploymentActive                                          bool
	ProjectStatus, DeploymentStatus, ProjectReadStatus, DeploymentReadStatus int
	ProjectCalls, DeploymentCalls, ProjectReads, DeploymentReads             int
	Local, ApplyBeforeFailure                                                bool
	ExpectedToken                                                            string
}

func AttachRecoveries(t testing.TB, fixture *API) *Recoveries {
	t.Helper()
	remote := &Recoveries{
		Project: api.ProjectResponse{ID: 9007199254740993, TeamID: 1, TeamSlug: "team", Name: "Recovered project", Slug: "recovered", Tags: []string{}, CreateTime: 100},
		Cloud: api.PlatformDeploymentResponse0{ID: 9223372036854775807, ProjectID: 9007199254740993, Name: "cloud", Kind: "cloud",
			CreateTime: 100, DeploymentType: "prod", Reference: "old-production", IsDefault: false, Region: "aws-eu-west-1", Class: "s16",
			DeploymentURL: "https://cloud.eu-west-1.convex.cloud", ExpiresAt: nullable.NewNullNullable[int64]()},
		ProjectActive: true,
	}
	check := func(r *http.Request) {
		t.Helper()
		if remote.ExpectedToken != "" && r.Header.Get("Authorization") != "Bearer "+remote.ExpectedToken {
			t.Error("recovery used wrong provider credential")
		}
		if r.URL.RawQuery != "" {
			t.Error("recovery invented query parameters")
		}
		if r.PathValue("team") != "" {
			if _, err := identity.ParseInteger(r.PathValue("team")); err != nil {
				t.Error("recovery lost canonical team identity")
			}
		}
		if r.PathValue("project") != "" {
			if _, err := identity.ParseInteger(r.PathValue("project")); err != nil {
				t.Error("recovery lost canonical project identity")
			}
		}
	}
	reply := func(w http.ResponseWriter, status int, body any) {
		if status == 0 {
			status = http.StatusOK
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status >= 400 {
			body = map[string]string{"code": "BadRequest", "message": "recovery-secret-sentinel: outside recovery window"}
		}
		if body != nil {
			if err := json.NewEncoder(w).Encode(body); err != nil {
				t.Error(err)
			}
		}
	}
	fixture.Handle(http.MethodPost, "/v1/teams/{team}/projects/{project}/recover", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		check(r)
		remote.ProjectCalls++
		if remote.ProjectStatus == 0 || remote.ProjectStatus == http.StatusOK || remote.ApplyBeforeFailure {
			remote.ProjectActive = true
		}
		reply(w, remote.ProjectStatus, nil)
	})
	fixture.Handle(http.MethodPost, "/v1/teams/{team}/deployments/{deployment}/recover", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		check(r)
		remote.DeploymentCalls++
		if remote.DeploymentStatus == 0 || remote.DeploymentStatus == http.StatusOK || remote.ApplyBeforeFailure {
			remote.DeploymentActive = true
		}
		reply(w, remote.DeploymentStatus, nil)
	})
	fixture.Handle(http.MethodGet, "/v1/projects/{project}", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		check(r)
		remote.ProjectReads++
		status := remote.ProjectReadStatus
		if status == 0 && !remote.ProjectActive {
			status = http.StatusNotFound
		}
		reply(w, status, remote.Project)
	})
	fixture.Handle(http.MethodGet, "/v1/deployments/{deployment}", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		check(r)
		remote.DeploymentReads++
		status := remote.DeploymentReadStatus
		if status == 0 && !remote.DeploymentActive {
			status = http.StatusNotFound
		}
		if remote.Local {
			reply(w, status, api.PlatformDeploymentResponse1{Name: "cloud", Kind: "local", ProjectID: remote.Cloud.ProjectID, Creator: 0,
				CreateTime: 100, DeploymentType: "dev", Port: 3210, DeviceName: "fixture", IsActive: true})
			return
		}
		reply(w, status, remote.Cloud)
	})
	return remote
}
