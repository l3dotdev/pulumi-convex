package testutil

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/oapi-codegen/nullable"
)

// CustomRoles supplies the same strict role contract to protocol/engine tests.
// Fields may be changed while holding Mu. No membership endpoint is registered.
type CustomRoles struct {
	Mu                                                   sync.Mutex
	Items                                                []api.CustomRoleResponse
	NextID                                               int64
	Creates, Updates, Deletes, Reads                     int
	ListStatus, CreateStatus, UpdateStatus, DeleteStatus int
	DeleteCode                                           string
	CreateTime                                           int64
	WrongResponseID, WrongResponseTeam                   bool
	UpdateAfterWriteStatus                               int
	Pagination                                           *api.PaginationMetadata
	PageSize                                             int
	CreateBodies                                         []api.CreateCustomRoleArgs
	UpdateBodies                                         []api.UpdateCustomRoleArgs
	DeleteBodies                                         []api.DeleteCustomRoleArgs
}

func AttachCustomRoles(t testing.TB, fixture *API) *CustomRoles {
	t.Helper()
	remote := &CustomRoles{Items: []api.CustomRoleResponse{}, NextID: 9007199254740993, CreateTime: 100, PageSize: 1}
	reply := func(w http.ResponseWriter, status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusNoContent {
			return
		}
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	teamID := func(r *http.Request) int64 {
		t.Helper()
		id, err := identity.ParseInteger(r.PathValue("team"))
		if err != nil {
			t.Error("role fixture received an invalid team path")
		}
		return id
	}
	fixture.Handle(http.MethodGet, "/v1/teams/{team}/list_custom_roles", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		remote.Reads++
		if remote.ListStatus != 0 {
			reply(w, remote.ListStatus, map[string]string{"code": "role-secret-sentinel"})
			return
		}
		team := teamID(r)
		query := r.URL.Query()
		if query.Get("limit") != "100" {
			t.Error("role listing omitted bounded page size")
		}
		start := 0
		if query.Has("cursor") {
			var err error
			start, err = strconv.Atoi(strings.TrimPrefix(query.Get("cursor"), "role-page-"))
			if err != nil || len(query) != 2 {
				t.Error("role cursor was not serialized exactly")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		} else if len(query) != 1 {
			t.Error("role listing invented a query selector")
		}
		items := []api.CustomRoleResponse{}
		for _, item := range remote.Items {
			if item.TeamID == team {
				items = append(items, item)
			}
		}
		if start < 0 || start > len(items) {
			t.Error("invalid fixture cursor")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		end := min(start+max(remote.PageSize, 1), len(items))
		page := slices.Clone(items[start:end])
		if page == nil {
			page = []api.CustomRoleResponse{}
		}
		if remote.WrongResponseTeam {
			for index := range page {
				page[index].TeamID++
			}
		}
		pagination := api.PaginationMetadata{}
		if end < len(items) {
			pagination = api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("role-page-" + strconv.Itoa(end))}
		}
		if remote.Pagination != nil {
			pagination = *remote.Pagination
		}
		reply(w, http.StatusOK, api.ListCustomRolesResponse{Items: page, Pagination: pagination})
	})
	fixture.Handle(http.MethodPost, "/v1/teams/{team}/create_custom_role", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		remote.Creates++
		var body api.CreateCustomRoleArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		remote.CreateBodies = append(remote.CreateBodies, body)
		status := remote.CreateStatus
		if status == 0 {
			status = http.StatusCreated
		}
		if status >= 400 {
			reply(w, status, map[string]string{"code": "role-secret-sentinel"})
			return
		}
		role := api.CustomRoleResponse{ID: remote.NextID, TeamID: teamID(r), Name: body.Name, Description: body.Description, Statements: body.Statements,
			CreateTime: remote.CreateTime, Creator: nullable.NewNullableWithValue(int64(0))}
		remote.NextID++
		remote.Items = append(remote.Items, role)
		if remote.WrongResponseTeam {
			role.TeamID++
		}
		reply(w, status, role)
	})
	fixture.Handle(http.MethodPost, "/v1/teams/{team}/update_custom_role", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		remote.Updates++
		var body api.UpdateCustomRoleArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		remote.UpdateBodies = append(remote.UpdateBodies, body)
		if remote.UpdateStatus != 0 {
			reply(w, remote.UpdateStatus, map[string]string{"code": "role-secret-sentinel"})
			return
		}
		team := teamID(r)
		index := slices.IndexFunc(remote.Items, func(role api.CustomRoleResponse) bool { return role.TeamID == team && role.ID == body.ID })
		if index < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		role := remote.Items[index]
		role.Name, role.Statements = body.Name, body.Statements
		if body.Description.IsSpecified() {
			role.Description = body.Description
		}
		remote.Items[index] = role
		if remote.UpdateAfterWriteStatus != 0 {
			reply(w, remote.UpdateAfterWriteStatus, map[string]string{"code": "role-secret-sentinel"})
			return
		}
		if remote.WrongResponseID {
			role.ID++
		}
		if remote.WrongResponseTeam {
			role.TeamID++
		}
		reply(w, http.StatusOK, role)
	})
	fixture.Handle(http.MethodPost, "/v1/teams/{team}/delete_custom_role", func(w http.ResponseWriter, r *http.Request) {
		remote.Mu.Lock()
		defer remote.Mu.Unlock()
		remote.Deletes++
		var body api.DeleteCustomRoleArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		remote.DeleteBodies = append(remote.DeleteBodies, body)
		if remote.DeleteStatus != 0 {
			reply(w, remote.DeleteStatus, map[string]string{"code": remote.DeleteCode, "message": "role-secret-sentinel"})
			return
		}
		team := teamID(r)
		index := slices.IndexFunc(remote.Items, func(role api.CustomRoleResponse) bool { return role.TeamID == team && role.ID == body.ID })
		if index < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		remote.Items = slices.Delete(remote.Items, index, index+1)
		w.WriteHeader(http.StatusOK)
	})
	return remote
}
