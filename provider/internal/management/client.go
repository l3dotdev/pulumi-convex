// Package management adapts the generated Management API to bounded,
// authenticated, secret-safe provider operations.
package management

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

const DefaultEndpoint = "https://api.convex.dev/v1"

// Verified by api/evidence/default-variable-batching.md; not a live guarantee.
const DefaultVariableBatchingVerified = true

type Options struct {
	AccessToken              *string
	Endpoint                 *string
	InsecureDevelopment      bool
	Timeout                  time.Duration
	MaxRetries               *int
	RetryMinDelay            time.Duration
	RetryMaxDelay            time.Duration
	MaxConcurrentRequests    *int
	RequestsPerSecond        *float64
	DefaultVariableBatchSize *int
	// Transport permits isolated TLS/fixture transports. The client always
	// retains its own authentication and redirect policy.
	Transport http.RoundTripper
}

type Config struct {
	accessToken string
	endpoint    *url.URL
	timeout     time.Duration
	retries     int
	retryMin    time.Duration
	retryMax    time.Duration
	concurrent  int
	rate        float64
	batchSize   int
}

// ResolveConfig snapshots environment defaults without changing the process.
// Explicit empty values are invalid; they never silently fall back to another
// identity. Unknown Pulumi configuration is deferred by the provider layer.
func ResolveConfig(options Options, lookup func(string) string) (Config, error) {
	token := lookup("CONVEX_ACCESS_TOKEN")
	if options.AccessToken != nil {
		token = *options.AccessToken
	}
	if token == "" || strings.ContainsFunc(token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return Config{}, errors.New("accessToken must be a nonempty bearer token without whitespace")
	}
	endpoint := lookup("CONVEX_ENDPOINT")
	if options.Endpoint != nil {
		endpoint = *options.Endpoint
	} else if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	base, err := validateEndpoint(endpoint, options.InsecureDevelopment)
	if err != nil {
		return Config{}, err
	}
	timeout := options.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	if timeout < time.Millisecond || timeout > 15*time.Minute {
		return Config{}, errors.New("request timeout must be between 1ms and 15m")
	}
	retries, minimum, maximum := 3, options.RetryMinDelay, options.RetryMaxDelay
	if options.MaxRetries != nil {
		retries = *options.MaxRetries
	}
	if minimum == 0 {
		minimum = 100 * time.Millisecond
	}
	if maximum == 0 {
		maximum = 5 * time.Second
	}
	if retries < 0 || retries > 10 || minimum < time.Millisecond ||
		maximum < minimum || maximum > time.Minute {
		return Config{}, errors.New("retry settings require 0–10 retries and 1ms <= minDelay <= maxDelay <= 1m")
	}
	concurrent, rate, batchSize := 5, float64(5), 20
	if !DefaultVariableBatchingVerified {
		batchSize = 1
	}
	if options.MaxConcurrentRequests != nil {
		concurrent = *options.MaxConcurrentRequests
	}
	if options.RequestsPerSecond != nil {
		rate = *options.RequestsPerSecond
	}
	if options.DefaultVariableBatchSize != nil {
		batchSize = *options.DefaultVariableBatchSize
	}
	if concurrent < 1 || concurrent > 64 || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0.1 || rate > 100 ||
		batchSize < 1 || batchSize > 50 || (!DefaultVariableBatchingVerified && batchSize > 1) {
		return Config{}, errors.New("request settings require 1–64 concurrent requests, 0.1–100 requests/second, and 1–50 verified batch entries")
	}
	return Config{
		accessToken: token, endpoint: base, timeout: timeout, retries: retries, retryMin: minimum, retryMax: maximum,
		concurrent: concurrent, rate: rate, batchSize: batchSize,
	}, nil
}

func validateEndpoint(endpoint string, insecure bool) (*url.URL, error) {
	base, err := url.Parse(endpoint)
	if err != nil || base.Hostname() == "" || base.Opaque != "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery ||
		base.Fragment != "" || strings.ContainsAny(endpoint, "\\?#") ||
		strings.ContainsFunc(endpoint, unicode.IsSpace) {
		return nil, errors.New("endpoint must be an absolute HTTP(S) base URL without user info, query, or fragment")
	}
	if base.Scheme != "https" && (base.Scheme != "http" || !insecure) {
		return nil, errors.New("endpoint requires HTTPS; HTTP requires explicit insecureDevelopment opt-in")
	}
	base.Path = strings.TrimRight(base.Path, "/")
	if base.RawPath != "" || strings.Contains(base.Path, "//") ||
		(base.Path != "" && path.Clean(base.Path) != base.Path) {
		return nil, errors.New("endpoint must have a canonical unescaped base path")
	}
	return base, nil
}

type Client struct {
	// API builds typed requests. Its HTTP doer is always this guarded client.
	// Handwritten operations must decode through Decode, not unbounded generated
	// WithResponses helpers.
	API       *api.Client
	config    Config
	http      *http.Client
	wait      func(context.Context, time.Duration) error
	admission *admission
	writesMu  sync.Mutex
	writes    map[int64]*defaultVariableQueue
	tuples    map[defaultVariableTuple][]*defaultVariableTurn
}

func New(options Options) (*Client, error) {
	config, err := ResolveConfig(options, os.Getenv)
	if err != nil {
		return nil, err
	}
	transport := options.Transport
	if transport == nil {
		transport = http.DefaultTransport.(*http.Transport).Clone()
	}
	client := &Client{
		config:    config,
		wait:      waitForRetry,
		admission: newAdmission(config.concurrent, config.rate),
		http: &http.Client{
			Transport: transport,
			Timeout:   config.timeout,
			// Reject every redirect: even same-origin redirects can change
			// mutation methods or target paths. No hidden request replay.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.New("management API redirects are not followed")
			},
		},
	}
	client.API, err = api.NewClient(config.endpoint.String(), api.WithHTTPClient(client))
	if err != nil {
		return nil, errors.New("cannot initialize Management API client")
	}
	return client, nil
}

// Do checks the destination before attaching authentication, including requests
// constructed by generated request builders or future request editors.
func (c *Client) Do(request *http.Request) (*http.Response, error) {
	if request == nil || request.URL == nil || request.URL.User != nil ||
		!sameOrigin(request.URL, c.config.endpoint) || !withinBase(request.URL, c.config.endpoint) ||
		(request.Host != "" && request.Host != request.URL.Host) {
		return nil, &notDispatched{cause: errors.New("management API request is outside the configured endpoint")}
	}
	if operation, ok := request.Context().Value(operationContextKey{}).(operationContract); ok &&
		!matchesOperation(request, c.config.endpoint.Path, operation) {
		return nil, &notDispatched{cause: errOperationMismatch}
	}
	ctx, cancel := context.WithTimeout(request.Context(), c.config.timeout)
	release, err := c.admission.acquire(ctx)
	if err != nil {
		cancel()
		return nil, &notDispatched{cause: err}
	}
	var once sync.Once
	finish := func() { once.Do(func() { release(); cancel() }) }
	if err := ctx.Err(); err != nil {
		finish()
		return nil, &notDispatched{cause: err}
	}
	copy := request.Clone(ctx)
	copy.Header.Set("Authorization", "Bearer "+c.config.accessToken)
	copy.Header.Set("Accept", "application/json")
	if copy.Method != http.MethodGet && copy.Method != http.MethodHead {
		// These headers make net/http consider otherwise non-idempotent
		// requests replayable on a reused connection.
		copy.Header.Del("Idempotency-Key")
		copy.Header.Del("X-Idempotency-Key")
	}
	if hook, ok := ctx.Value(dispatchHookKey{}).(dispatchHook); ok {
		if err := hook(copy); err != nil {
			finish()
			return nil, &notDispatched{cause: err}
		}
	}
	response, err := c.http.Do(copy)
	if err != nil {
		finish()
		// net/http errors may contain URLs, query values, or custom transport
		// text. Retain only cancellation identity, never the raw error.
		if errors.Is(err, context.Canceled) {
			return nil, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, context.DeadlineExceeded
		}
		return nil, errors.New("management API transport failed; a sent mutation may have an uncertain outcome")
	}
	if response.StatusCode == http.StatusTooManyRequests {
		c.admission.throttle(response.Header.Get("Retry-After"), c.config.retryMin, c.config.retryMax)
	}
	if response.Body == nil || response.Body == http.NoBody {
		finish()
	} else {
		body := &admittedBody{ReadCloser: response.Body}
		stop := context.AfterFunc(ctx, finish)
		body.finish = func() { stop(); finish() }
		response.Body = body
	}
	return response, nil
}

func sameOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if u.Port() != "" {
			return u.Port()
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

func withinBase(target, base *url.URL) bool {
	// Reject encoded slashes/dot segments before any transport/proxy can
	// reinterpret them. Dynamic API path inputs are validated by adapters.
	if target.RawPath != "" || strings.Contains(target.Path, "\\") ||
		path.Clean(target.Path) != target.Path {
		return false
	}
	return target.Path == base.Path || strings.HasPrefix(target.Path, base.Path+"/")
}
