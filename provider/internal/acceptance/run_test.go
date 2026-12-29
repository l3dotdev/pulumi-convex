package acceptance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
)

func validEnvironment(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"CONVEX_ACCEPTANCE": "1", "CONVEX_ACCEPTANCE_DEDICATED_TEAM": "1",
		"CONVEX_ACCEPTANCE_TEAM_ID": "1", "CONVEX_ACCEPTANCE_ACCESS_TOKEN": "acceptance-secret-sentinel",
		"CONVEX_ACCEPTANCE_RECORDS_DIR": t.TempDir(),
	}
}

func TestDisabledAndDryRunGatesDoNothing(t *testing.T) {
	t.Parallel()
	for _, dryRun := range []bool{false, true} {
		credentialReads := 0
		config, skipped, err := Load(Ordinary, func(key string) string {
			if key == "CONVEX_ACCEPTANCE" && dryRun {
				return "1"
			}
			if key == "CONVEX_ACCEPTANCE_DRY_RUN" && dryRun {
				return "1"
			}
			if strings.Contains(key, "TOKEN") {
				credentialReads++
			}
			return ""
		})
		if err != nil || !strings.Contains(skipped, "NOT RUN") || credentialReads != 0 {
			t.Fatalf("disabled/dry-run gate consulted credentials: %v", err)
		}
		if _, err := Begin(t.Context(), config); err == nil {
			t.Fatal("disabled acceptance constructed a run")
		}
	}
}

func TestSeparateScopeGatesAndConfiguration(t *testing.T) {
	t.Parallel()
	for _, scope := range []Scope{Privileged, Restricted, Code, Credentials} {
		environment := validEnvironment(t)
		if _, skipped, err := Load(scope, func(key string) string { return environment[key] }); err != nil || skipped == "" {
			t.Fatal("separately unauthorized scope was enabled")
		}
		environment["CONVEX_ACCEPTANCE_PRIVILEGED"] = "1"
		environment["CONVEX_ACCEPTANCE_RESTRICTED"] = "1"
		environment["CONVEX_ACCEPTANCE_CODE"] = "1"
		environment["CONVEX_ACCEPTANCE_CREDENTIALS"] = "1"
		environment["CONVEX_ACCEPTANCE_DEDICATED_ACCOUNT"] = "1"
		environment["CONVEX_ACCEPTANCE_CREDENTIAL_CONTEXT"] = "personalAccessToken"
		config, skipped, err := Load(scope, func(key string) string { return environment[key] })
		if err != nil || skipped != "" || !config.enabled || config.teamID != "1" {
			t.Fatalf("explicit scope configuration: %v", err)
		}
		if strings.Contains(fmt.Sprintf("%v %#v", config, config), "acceptance-secret-sentinel") {
			t.Fatal("configuration formatting exposed credentials")
		}
	}
	for _, fixture := range []struct{ key, value string }{
		{"CONVEX_ACCEPTANCE_DEDICATED_TEAM", ""}, {"CONVEX_ACCEPTANCE_TEAM_ID", "01"},
		{"CONVEX_ACCEPTANCE_ACCESS_TOKEN", ""}, {"CONVEX_ACCEPTANCE_RECORDS_DIR", "relative"},
		{"CONVEX_ACCEPTANCE_TIMEOUT_SECONDS", "1801"}, {"CONVEX_ACCEPTANCE_TIMEOUT_SECONDS", "bad"},
	} {
		environment := validEnvironment(t)
		environment[fixture.key] = fixture.value
		if _, _, err := Load(Ordinary, func(key string) string { return environment[key] }); err == nil {
			t.Fatalf("invalid acceptance setting %s accepted", fixture.key)
		}
	}
	if _, _, err := Load(Scope("unknown"), func(string) string { return "" }); err == nil {
		t.Fatal("unknown acceptance scope accepted")
	}
}

func fixtureRun(t *testing.T) (*Run, *testutil.API) {
	t.Helper()
	environment := validEnvironment(t)
	config, skipped, err := Load(Ordinary, func(key string) string { return environment[key] })
	if err != nil || skipped != "" {
		t.Fatal(err)
	}
	fixture := testutil.NewAPI(t)
	client, err := management.New(fixture.Options(config.accessToken))
	if err != nil {
		t.Fatal(err)
	}
	run, err := begin(t.Context(), config, client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.cancel)
	return run, fixture
}

func TestOwnedCleanupReverseOrderAndPersistentReceipts(t *testing.T) {
	t.Parallel()
	run, fixture := fixtureRun(t)
	var deleted []string
	var mutex sync.Mutex
	for _, id := range []string{"123", "124"} {
		fixture.Handle(http.MethodPost, "/v1/projects/"+id+"/delete", func(w http.ResponseWriter, r *http.Request) {
			mutex.Lock()
			deleted = append(deleted, id)
			mutex.Unlock()
			w.WriteHeader(http.StatusOK)
		})
		name, err := run.Name("project")
		if err != nil {
			t.Fatal(err)
		}
		err = run.Track(Object{Kind: ProjectKind, ID: id, Name: name, TeamID: run.TeamID()}, func(ctx context.Context, id string) error {
			if ctx.Err() != nil || run.Context().Err() == nil {
				t.Error("cleanup did not have an independent bounded context")
			}
			response, requestErr := run.Client().API.DeleteProject(ctx, mustID(t, id))
			_, err := management.Decode[struct{}]("POST /projects/{project_id}/delete", response, requestErr)
			if response != nil {
				_ = response.Body.Close()
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(run.path)
		if err != nil || !strings.Contains(string(data), `"id": "`+id+`"`) ||
			strings.Contains(string(data), "acceptance-secret-sentinel") {
			t.Fatal("known identity was not durably recorded without secrets")
		}
	}
	if !run.ProviderArgs().Get("accessToken").IsSecret() {
		t.Fatal("acceptance provider token is not secret")
	}
	if err := run.Track(Object{Kind: ProjectKind, ID: "999", Name: "foreign", TeamID: run.TeamID()}, nil); err == nil {
		t.Fatal("foreign resource was accepted for cleanup")
	}
	if err := run.Close(); err != nil {
		t.Fatal(err)
	}
	mutex.Lock()
	defer mutex.Unlock()
	if !reflect.DeepEqual(deleted, []string{"124", "123"}) {
		t.Fatalf("cleanup did not use only reverse-ordered owned identities: %v", deleted)
	}
	if err := run.Close(); err != nil || len(deleted) != 2 {
		t.Fatal("successful cleanup replayed")
	}
	data, err := os.ReadFile(run.path)
	if err != nil || strings.Count(string(data), `"cleanupStatus": "deleted"`) != 2 {
		t.Fatal("successful cleanup was not recorded")
	}
}

func mustID(t *testing.T, text string) int64 {
	t.Helper()
	if text == "123" {
		return 123
	}
	if text == "124" {
		return 124
	}
	t.Fatal("cleanup received an unowned identity")
	return 0
}

func TestCleanupFailureIsRecordedWithoutSecretOrReplay(t *testing.T) {
	t.Parallel()
	run, _ := fixtureRun(t)
	name, _ := run.Name("project")
	calls := 0
	if err := run.Track(Object{Kind: ProjectKind, ID: "123", Name: name, TeamID: "1"}, func(context.Context, string) error {
		calls++
		return errors.New("acceptance-secret-sentinel")
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := run.Close(); err == nil || strings.Contains(err.Error(), "acceptance-secret-sentinel") {
			t.Fatal("failed cleanup was misreported or leaked a credential")
		}
	}
	data, err := os.ReadFile(run.path)
	if err != nil || !strings.Contains(string(data), `"cleanupStatus": "failed"`) ||
		strings.Contains(string(data), "acceptance-secret-sentinel") || calls != 1 {
		t.Fatal("failed cleanup receipt/replay safety regressed")
	}
}

func TestTrackingGuardsAndJournalFailureRetention(t *testing.T) {
	t.Parallel()
	run, _ := fixtureRun(t)
	name, _ := run.Name("project")
	for _, object := range []Object{
		{Kind: ProjectKind, ID: "123", Name: name, TeamID: "2"},
		{Kind: ProjectKind, ID: "secret-sentinel", Name: name, TeamID: "1"},
		{Kind: Kind("unknown"), ID: "123", Name: name, TeamID: "1"},
	} {
		if err := run.Track(object, func(context.Context, string) error { return nil }); err == nil ||
			strings.Contains(err.Error(), "secret-sentinel") {
			t.Fatal("unowned/invalid cleanup identity accepted or echoed")
		}
	}
	directory := run.config.recordsDir
	run.config.recordsDir = filepath.Join(t.TempDir(), "missing")
	cleaned := false
	if err := run.Track(Object{Kind: ProjectKind, ID: "123", Name: name, TeamID: "1"}, func(context.Context, string) error {
		cleaned = true
		return nil
	}); err == nil {
		t.Fatal("journal failure was ignored")
	}
	run.config.recordsDir = directory
	if err := run.Close(); err != nil || !cleaned {
		t.Fatal("known identity was lost after a journal write failure")
	}
}

func TestBoundedPolling(t *testing.T) {
	t.Parallel()
	calls := 0
	if err := Poll(t.Context(), time.Second, time.Millisecond, func(context.Context) (bool, error) {
		calls++
		return calls == 2, nil
	}); err != nil || calls != 2 {
		t.Fatalf("bounded convergence: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Poll(ctx, time.Second, time.Millisecond, func(context.Context) (bool, error) {
		t.Fatal("canceled poll executed a read")
		return false, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatal("poll lost cancellation")
	}
	if err := Poll(t.Context(), 2*time.Millisecond, time.Millisecond, func(context.Context) (bool, error) {
		return false, nil
	}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("poll did not honor its deadline")
	}
	if err := Poll(t.Context(), time.Second, 0, func(context.Context) (bool, error) { return true, nil }); err == nil {
		t.Fatal("unbounded/invalid polling settings accepted")
	}
	if err := Poll(t.Context(), time.Second, time.Millisecond, func(context.Context) (bool, error) {
		return false, errors.New("acceptance-secret-sentinel")
	}); err == nil || strings.Contains(err.Error(), "acceptance-secret-sentinel") {
		t.Fatal("unsafe polling error escaped")
	}
}

func TestIdentityFamiliesAndLateManualRecords(t *testing.T) {
	t.Parallel()
	for _, object := range []Object{
		{Kind: ProjectKind, ID: "123"}, {Kind: PersonalTokenKind, ID: "123"},
		{Kind: DeploymentKind, ID: "fixture-cloud"},
		{Kind: DeployKeyKind, ID: "v1/deploy-key/cloud/123"},
		{Kind: PreviewKeyKind, ID: "v1/preview-key/1/123"},
		{Kind: TeamTokenKind, ID: "v1/team-token/1/123", TeamID: "1"},
		{Kind: CustomRoleKind, ID: "v1/custom-role/1/123", TeamID: "1"},
		{Kind: DomainKind, ID: "v1/domain/cloud/convexSite/app.example.com"},
		{Kind: DefaultVariableKind, ID: "v1/default-variable/1/prod/NAME"},
	} {
		if !validIdentity(object) {
			t.Fatal("documented identity family rejected")
		}
	}
	if validIdentity(Object{Kind: TeamTokenKind, ID: "v1/team-token/2/123", TeamID: "1"}) ||
		validIdentity(Object{Kind: DeploymentKind, ID: "prod:cloud|secret"}) {
		t.Fatal("foreign team or secret-bearing deployment identifier accepted")
	}
	run, _ := fixtureRun(t)
	for _, label := range []string{"", "Uppercase", "label-is-far-too-long"} {
		if _, err := run.Name(label); err == nil {
			t.Fatal("unsafe name label accepted")
		}
	}
	first, _ := run.Name("project")
	late, _ := run.Name("project")
	if err := run.Track(Object{Kind: ProjectKind, ID: "123", Name: first, TeamID: "1"}, func(context.Context, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := run.Track(Object{Kind: ProjectKind, ID: "123", Name: late, TeamID: "1"}, nil); err == nil {
		t.Fatal("duplicate remote identity accepted")
	}
	if err := run.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Name("project"); err == nil {
		t.Fatal("closed run issued a new name")
	}
	if err := run.Track(Object{Kind: ProjectKind, ID: "124", Name: late, TeamID: "1"}, nil); err == nil {
		t.Fatal("late identity was not flagged for manual attention")
	}
	if err := run.Close(); err == nil {
		t.Fatal("manual cleanup requirement was ignored")
	}
	data, err := os.ReadFile(run.path)
	if err != nil || !strings.Contains(string(data), `"cleanupStatus": "manual"`) {
		t.Fatal("late known identity was lost instead of journaled")
	}
}

func TestBeginPreparesReceiptsWithoutCredentialDiscovery(t *testing.T) {
	t.Parallel()
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer server.Close()
	environment := validEnvironment(t)
	environment["CONVEX_ACCEPTANCE_ENDPOINT"] = server.URL + "/v1"
	environment["CONVEX_ACCEPTANCE_TIMEOUT_SECONDS"] = "2"
	config, skipped, err := Load(Ordinary, func(key string) string { return environment[key] })
	if err != nil || skipped != "" {
		t.Fatal(err)
	}
	run, err := Begin(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 || run.Client() == nil || run.TeamID() != "1" {
		t.Fatal("acceptance setup made credential-discovery calls")
	}
	if err := run.Close(); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(t.TempDir(), "file-not-directory")
	if err := os.WriteFile(blocked, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.recordsDir = blocked
	if _, err := Begin(t.Context(), config); err == nil || calls != 0 {
		t.Fatal("receipt-directory failure was not reported before remote work")
	}
}
