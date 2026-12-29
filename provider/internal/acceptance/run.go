// Package acceptance supplies explicitly gated, run-owned live-test infrastructure.
// Constructing/importing the package never contacts Convex.
package acceptance

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type Scope string

const (
	Ordinary    Scope = "ordinary"
	Privileged  Scope = "privileged"
	Restricted  Scope = "restricted"
	Code        Scope = "code"
	Credentials Scope = "credentials"
)

type Config struct {
	scope             Scope
	enabled           bool
	teamID            string
	accessToken       string
	endpoint          string
	recordsDir        string
	timeout           time.Duration
	credentialContext string
}

func (Config) String() string   { return "<redacted acceptance configuration>" }
func (Config) GoString() string { return "<redacted acceptance configuration>" }

// Load returns an explicit NOT RUN reason before reading credential defaults
// when the selected scope has not been enabled.
func Load(scope Scope, lookup func(string) string) (Config, string, error) {
	switch scope {
	case Ordinary, Privileged, Restricted, Code, Credentials:
	default:
		return Config{}, "", errors.New("unknown acceptance scope")
	}
	if lookup("CONVEX_ACCEPTANCE") != "1" {
		return Config{}, "NOT RUN: acceptance is not explicitly enabled", nil
	}
	if lookup("CONVEX_ACCEPTANCE_DRY_RUN") == "1" {
		return Config{}, "NOT RUN: acceptance dry-run is enabled; no infrastructure will be created", nil
	}
	if (scope == Privileged || scope == Restricted || scope == Credentials) && lookup("CONVEX_ACCEPTANCE_PRIVILEGED") != "1" {
		return Config{}, "NOT RUN: privileged acceptance is not separately authorized", nil
	}
	if scope == Restricted && lookup("CONVEX_ACCEPTANCE_RESTRICTED") != "1" {
		return Config{}, "NOT RUN: restricted integration acceptance is not separately authorized", nil
	}
	if scope == Code && lookup("CONVEX_ACCEPTANCE_CODE") != "1" {
		return Config{}, "NOT RUN: code acceptance is not separately authorized", nil
	}
	if scope == Credentials && lookup("CONVEX_ACCEPTANCE_CREDENTIALS") != "1" {
		return Config{}, "NOT RUN: credential acceptance is not separately authorized", nil
	}
	if scope == Credentials && lookup("CONVEX_ACCEPTANCE_DEDICATED_ACCOUNT") != "1" {
		return Config{}, "", errors.New("credential acceptance requires a dedicated disposable account acknowledgment; PAT scope is not confined to the dedicated team")
	}
	if lookup("CONVEX_ACCEPTANCE_DEDICATED_TEAM") != "1" {
		return Config{}, "", errors.New("acceptance requires explicit dedicated-team acknowledgment")
	}
	config := Config{
		scope: scope, enabled: true, teamID: lookup("CONVEX_ACCEPTANCE_TEAM_ID"),
		accessToken: lookup("CONVEX_ACCEPTANCE_ACCESS_TOKEN"), endpoint: management.DefaultEndpoint,
		recordsDir: lookup("CONVEX_ACCEPTANCE_RECORDS_DIR"), timeout: 10 * time.Minute,
		credentialContext: lookup("CONVEX_ACCEPTANCE_CREDENTIAL_CONTEXT"),
	}
	if _, err := identity.ParseInteger(config.teamID); err != nil {
		return Config{}, "", errors.New("acceptance requires a valid dedicated-team ID")
	}
	if config.accessToken == "" {
		return Config{}, "", errors.New("acceptance requires its own explicitly supplied access token")
	}
	if config.recordsDir == "" || !filepath.IsAbs(config.recordsDir) {
		return Config{}, "", errors.New("acceptance requires an absolute persistent receipts directory")
	}
	if endpoint := lookup("CONVEX_ACCEPTANCE_ENDPOINT"); endpoint != "" {
		config.endpoint = endpoint
	}
	if config.credentialContext == "" {
		config.credentialContext = "unknown"
	}
	if scope == Credentials && config.credentialContext != "personalAccessToken" {
		return Config{}, "", errors.New("credential acceptance requires an independently managed bootstrap PAT and explicit personalAccessToken credential context")
	}
	if timeout := lookup("CONVEX_ACCEPTANCE_TIMEOUT_SECONDS"); timeout != "" {
		seconds, err := strconv.ParseInt(timeout, 10, 64)
		if err != nil || seconds < 1 || seconds > 1800 {
			return Config{}, "", errors.New("acceptance timeout must be 1–1800 seconds")
		}
		config.timeout = time.Duration(seconds) * time.Second
	}
	return config, "", nil
}

func Require(t testing.TB, scope Scope) *Run {
	t.Helper()
	config, skipped, err := Load(scope, os.Getenv)
	if skipped != "" {
		t.Skip(skipped)
	}
	if err != nil {
		t.Fatal(err)
	}
	run, err := Begin(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := run.Close(); err != nil {
			t.Error(err)
		}
	})
	return run
}

type Kind string

const (
	ProjectKind         Kind = "project"
	DeploymentKind      Kind = "deployment"
	DeployKeyKind       Kind = "deploy-key"
	PreviewKeyKind      Kind = "preview-key"
	PersonalTokenKind   Kind = "personal-token"
	TeamTokenKind       Kind = "team-token"
	CustomRoleKind      Kind = "custom-role"
	DomainKind          Kind = "domain"
	DefaultVariableKind Kind = "default-variable"
)

type Object struct {
	Kind   Kind   `json:"kind"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	TeamID string `json:"teamId"`
}

type receipt struct {
	Object
	Status     string    `json:"cleanupStatus"`
	RecordedAt time.Time `json:"recordedAt"`
}

type entry struct {
	receipt
	cleanup func(context.Context, string) error
}

type Run struct {
	mu        sync.Mutex
	cleanupMu sync.Mutex
	config    Config
	id        string
	path      string
	ctx       context.Context
	cancel    context.CancelFunc
	client    *management.Client
	issued    map[string]bool
	entries   []entry
	closed    bool
	counter   int
}

func Begin(ctx context.Context, config Config) (*Run, error) {
	if !config.enabled {
		return nil, errors.New("acceptance is disabled; no client, receipt, or remote object was created")
	}
	client, err := management.New(management.Options{AccessToken: &config.accessToken, Endpoint: &config.endpoint})
	if err != nil {
		return nil, err
	}
	return begin(ctx, config, client)
}

func begin(ctx context.Context, config Config, client *management.Client) (*Run, error) {
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return nil, errors.New("cannot allocate unique acceptance run identity")
	}
	if err := os.MkdirAll(config.recordsDir, 0o700); err != nil {
		return nil, errors.New("cannot prepare acceptance receipt directory; no remote calls made")
	}
	ctx, cancel := context.WithTimeout(ctx, config.timeout)
	id := "pc-" + hex.EncodeToString(nonce)
	run := &Run{
		config: config, id: id, path: filepath.Join(config.recordsDir, id+".json"),
		ctx: ctx, cancel: cancel, client: client, issued: make(map[string]bool),
	}
	if err := run.persist(); err != nil {
		cancel()
		return nil, err
	}
	return run, nil
}

func (r *Run) Context() context.Context   { return r.ctx }
func (r *Run) Client() *management.Client { return r.client }
func (r *Run) TeamID() string             { return r.config.teamID }

func (r *Run) ProviderArgs() property.Map {
	return property.NewMap(map[string]property.Value{
		"accessToken": property.New(r.config.accessToken).WithSecret(true),
		"endpoint":    property.New(r.config.endpoint), "teamId": property.New(r.config.teamID),
		"credentialContext": property.New(r.config.credentialContext),
	})
}

func (r *Run) Name(label string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || len(label) < 1 || len(label) > 12 || strings.ContainsFunc(label, func(c rune) bool {
		return c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9')
	}) {
		return "", errors.New("acceptance names require an active run and a short lowercase metadata label")
	}
	r.counter++
	name := fmt.Sprintf("%s-%s-%d", r.id, label, r.counter)
	r.issued[name] = true
	if err := r.persist(); err != nil {
		return "", err // No name is returned for use in a remote creation.
	}
	return name, nil
}

// Track must be called immediately when a creation result reveals its ID,
// including a partial-success result. Never load a journal to choose deletions.
func (r *Run) Track(object Object, cleanup func(context.Context, string) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if object.TeamID != r.config.teamID || !r.issued[object.Name] || !validIdentity(object) {
		return errors.New("refusing to track a foreign, unissued, or invalid acceptance identity")
	}
	for _, existing := range r.entries {
		if existing.Kind == object.Kind && existing.ID == object.ID {
			return errors.New("acceptance identity is already owned by this run")
		}
	}
	r.issued[object.Name] = false
	status := "pending"
	if r.closed || cleanup == nil {
		status = "manual"
	}
	r.entries = append(r.entries, entry{receipt: receipt{Object: object, Status: status, RecordedAt: time.Now().UTC()}, cleanup: cleanup})
	if err := r.persist(); err != nil {
		return err // The in-memory entry remains available for cleanup.
	}
	if status == "manual" {
		return errors.New("known acceptance identity recorded for manual attention; cleanup was unavailable or already started")
	}
	return nil
}

func validIdentity(object Object) bool {
	switch object.Kind {
	case ProjectKind, PersonalTokenKind:
		_, err := identity.ParseInteger(object.ID)
		return err == nil
	case DeploymentKind:
		return object.ID != "" && len(object.ID) <= 256 && !strings.ContainsFunc(object.ID, func(c rune) bool {
			return c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9')
		})
	case DeployKeyKind, PreviewKeyKind, TeamTokenKind, CustomRoleKind, DomainKind, DefaultVariableKind:
		mapping := map[Kind]identity.Kind{
			DeployKeyKind: identity.DeployKey, PreviewKeyKind: identity.PreviewDeployKey,
			TeamTokenKind: identity.TeamAccessToken, CustomRoleKind: identity.CustomRole,
			DomainKind: identity.CustomDomain, DefaultVariableKind: identity.DefaultEnvironmentVariable,
		}
		parts, err := identity.Decode(mapping[object.Kind], object.ID)
		return err == nil && ((object.Kind != TeamTokenKind && object.Kind != CustomRoleKind) || parts[0] == object.TeamID)
	default:
		return false
	}
}

func (r *Run) Close() error {
	r.cleanupMu.Lock()
	defer r.cleanupMu.Unlock()
	r.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r.mu.Lock()
	r.closed = true
	length := len(r.entries)
	r.mu.Unlock()
	failures := 0
	for i := length - 1; i >= 0; i-- {
		r.mu.Lock()
		entry := r.entries[i]
		r.mu.Unlock()
		if entry.Status == "pending" {
			if err := entry.cleanup(ctx, entry.ID); err != nil {
				entry.Status = "failed"
			} else {
				entry.Status = "deleted"
			}
			r.mu.Lock()
			r.entries[i].Status = entry.Status
			if err := r.persist(); err != nil {
				failures++
			}
			r.mu.Unlock()
		}
		if entry.Status != "deleted" {
			failures++
		}
	}
	if failures != 0 {
		return fmt.Errorf("acceptance cleanup requires manual attention (%d issues); consult saved run receipts", failures)
	}
	return nil
}

func (r *Run) persist() error {
	names := make([]string, 0, len(r.issued))
	for name := range r.issued {
		names = append(names, name)
	}
	slices.Sort(names)
	objects := make([]receipt, len(r.entries))
	for i := range r.entries {
		objects[i] = r.entries[i].receipt
	}
	data, err := json.MarshalIndent(struct {
		RunID   string    `json:"runId"`
		TeamID  string    `json:"teamId"`
		Scope   Scope     `json:"scope"`
		Names   []string  `json:"issuedNames"`
		Objects []receipt `json:"objects"`
	}{r.id, r.config.teamID, r.config.scope, names, objects}, "", "  ")
	if err != nil {
		return errors.New("cannot encode acceptance receipts")
	}
	file, err := os.CreateTemp(r.config.recordsDir, ".receipt-*.json")
	if err != nil {
		return errors.New("cannot persist acceptance receipts")
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return errors.New("cannot write acceptance receipts")
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return errors.New("cannot synchronize acceptance receipts")
	}
	if err := file.Close(); err != nil {
		return errors.New("cannot close acceptance receipts")
	}
	if err := os.Rename(file.Name(), r.path); err != nil {
		return errors.New("cannot atomically save acceptance receipts")
	}
	return nil
}

func Poll(ctx context.Context, timeout, interval time.Duration, check func(context.Context) (bool, error)) error {
	if timeout < time.Millisecond || timeout > 5*time.Minute || interval < time.Millisecond || interval > timeout {
		return errors.New("acceptance polling requires bounded timeout and interval")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		done, err := check(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return context.Canceled
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return context.DeadlineExceeded
			}
			var safe *management.Failure
			if errors.As(err, &safe) {
				return safe
			}
			return errors.New("acceptance poll failed without a safe diagnostic")
		}
		if done {
			return nil
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
