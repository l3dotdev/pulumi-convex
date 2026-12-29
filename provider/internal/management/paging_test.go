package management

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/oapi-codegen/nullable"
)

func TestLaterPageLookupOverHTTP(t *testing.T) {
	t.Parallel()
	var cursors []string
	var mutex sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/teams/1/list_custom_roles" {
			t.Error("unexpected paging request")
		}
		cursor := r.URL.Query().Get("cursor")
		mutex.Lock()
		cursors = append(cursors, cursor)
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch cursor {
		case "":
			_, _ = io.WriteString(w, `{"items":[],"pagination":{"hasMore":true,"nextCursor":"empty-page"}}`)
		case "empty-page":
			_, _ = io.WriteString(w, `{"items":[{"id":2,"teamId":1,"name":"fixture","statements":[],"createTime":100}],"pagination":{"hasMore":true,"nextCursor":"last-page"}}`)
		case "last-page":
			_, _ = io.WriteString(w, `{"items":[{"id":3,"teamId":1,"name":"target","statements":[],"createTime":100}],"pagination":{"hasMore":false,"nextCursor":null}}`)
		default:
			t.Error("unexpected cursor")
		}
	}))
	defer server.Close()
	client, err := New(Options{AccessToken: ptr("bootstrap"), Endpoint: ptr(server.URL + "/v1"), InsecureDevelopment: true})
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(ctx context.Context, cursor *string) (Page[api.CustomRoleResponse], error) {
		return Call[Page[api.CustomRoleResponse]](ctx, client, "GET /teams/{team_id}/list_custom_roles",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.ListCustomRoles(ctx, 1, &api.ListCustomRolesParams{Cursor: cursor})
			})
	}
	role, found, err := Find(context.Background(), 10, fetch, func(role api.CustomRoleResponse) bool { return role.ID == 3 })
	mutex.Lock()
	defer mutex.Unlock()
	if err != nil || !found || role.ID != 3 || !reflect.DeepEqual(cursors, []string{"", "empty-page", "last-page"}) {
		t.Fatalf("later-page lookup: found=%v cursors=%v error=%v", found, cursors, err)
	}
}

func TestPaginationGuards(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		name   string
		pages  []Page[int]
		limit  int
		reason string
	}{
		{"repeated", []Page[int]{
			{Pagination: api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("sentinel-cursor")}},
			{Pagination: api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("sentinel-cursor")}},
		}, 10, "repeated"},
		{"missing", []Page[int]{{Pagination: api.PaginationMetadata{HasMore: true}}}, 10, "usable continuation"},
		{"null", []Page[int]{{Pagination: api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullNullable[string]()}}}, 10, "usable continuation"},
		{"empty", []Page[int]{{Pagination: api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("")}}}, 10, "usable continuation"},
		{"bounded", []Page[int]{{Pagination: api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("next")}}}, 1, "limit exceeded"},
		{"invalid limit", nil, 0, "limit must"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			index := 0
			err := WalkPages(context.Background(), fixture.limit, func(context.Context, *string) (Page[int], error) {
				if index >= len(fixture.pages) {
					t.Fatal("unexpected extra page fetch")
				}
				page := fixture.pages[index]
				index++
				return page, nil
			}, func(int) (bool, error) { return true, nil })
			if err == nil || !strings.Contains(err.Error(), fixture.reason) || strings.Contains(err.Error(), "sentinel-cursor") {
				t.Fatalf("bad pagination diagnostic: %v", err)
			}
		})
	}
}

func TestPaginationStopsOnErrorsOrMatches(t *testing.T) {
	t.Parallel()
	terminal := errors.New("fixture failure")
	_, found, err := Find(context.Background(), 10, func(context.Context, *string) (Page[int], error) {
		return Page[int]{}, terminal
	}, func(int) bool { return false })
	if found || !errors.Is(err, terminal) {
		t.Fatal("fetch failure became absence")
	}
	calls := 0
	fetch := func(context.Context, *string) (Page[int], error) {
		calls++
		return Page[int]{Items: []int{1, 2}, Pagination: api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("next")}}, nil
	}
	_, found, err = Find(context.Background(), 10, fetch, func(item int) bool { return item == 1 })
	if err != nil || !found || calls != 1 {
		t.Fatal("conclusive match did not stop traversal")
	}
	err = WalkPages(context.Background(), 10, fetch, func(int) (bool, error) { return false, terminal })
	if !errors.Is(err, terminal) {
		t.Fatal("visitor error was discarded")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := calls
	err = WalkPages(ctx, 10, fetch, func(int) (bool, error) { return true, nil })
	if !errors.Is(err, context.Canceled) || calls != before {
		t.Fatal("canceled traversal issued a request")
	}
	_, found, err = Find(context.Background(), 10, func(context.Context, *string) (Page[int], error) {
		return Page[int]{}, nil
	}, func(int) bool { return false })
	if err != nil || found {
		t.Fatal("terminal empty page did not establish absence")
	}
}

func TestQueryOmissionAndRepeatedFilters(t *testing.T) {
	t.Parallel()
	request, err := api.NewListProjectsRequest("https://fixture.invalid/v1/", 123, &api.ListProjectsParams{
		Q: ptr("comma,+ space&x=y"), Limit: ptr(int64(25)),
		Tag: ptr([]string{"red,blue", "a+b c&d", "red,blue"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	query := request.URL.Query()
	if request.URL.RawQuery != "limit=25&q=comma%2C%2B%20space%26x%3Dy&tag=red%2Cblue&tag=a%2Bb%20c%26d&tag=red%2Cblue" {
		t.Fatalf("repeated filter wire contract changed: %s", request.URL.RawQuery)
	}
	if !reflect.DeepEqual(query["tag"], []string{"red,blue", "a+b c&d", "red,blue"}) ||
		query.Get("q") != "comma,+ space&x=y" || query.Get("limit") != "25" || query.Has("cursor") {
		t.Fatalf("incorrect repeated filter encoding: %s", request.URL.RawQuery)
	}
	for _, empty := range []nullable.Nullable[int64]{nil, nullable.NewNullNullable[int64]()} {
		request, err := api.NewListAuditLogEventsRequest("https://fixture.invalid/v1/", 123, &api.ListAuditLogEventsParams{
			From: 0, To: 100, MemberID: OptionalQuery(empty), Limit: OptionalQuery(empty),
		})
		if err != nil {
			t.Fatal(err)
		}
		if query := request.URL.Query(); query.Has("memberId") || query.Has("limit") || query.Has("cursor") ||
			query.Get("from") != "0" || query.Get("to") != "100" {
			t.Fatalf("absent/null query not omitted: %s", request.URL.RawQuery)
		}
	}
	falseValue := OptionalQuery(nullable.NewNullableWithValue(false))
	zeroValue := OptionalQuery(nullable.NewNullableWithValue(int64(0)))
	emptyValue := OptionalQuery(nullable.NewNullableWithValue(""))
	if falseValue == nil || *falseValue || zeroValue == nil || *zeroValue != 0 || emptyValue == nil || *emptyValue != "" {
		t.Fatal("explicit false/zero/empty filters lost")
	}
}

func TestMissingPaginationFieldsAreNotAbsence(t *testing.T) {
	t.Parallel()
	response := fixtureResponse(t, 200, `{"items":[],"pagination":{}}`)
	_, err := Decode[Page[api.CustomRoleResponse]]("GET /teams/{team_id}/list_custom_roles", response, nil)
	_ = response.Body.Close()
	assertFailure(t, err, Contract, false)
}
