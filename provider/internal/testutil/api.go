// Package testutil provides strict, local-only provider verification fixtures.
package testutil

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

const maximumRequestBytes = 1 << 20

type Record struct {
	Started  time.Time
	Finished time.Time
	Method   string
	Path     string
	RawQuery string
	Header   http.Header
	Body     []byte
}

type API struct {
	server    *httptest.Server
	mux       *http.ServeMux
	transport *http.Transport
	mu        sync.Mutex
	records   []Record
	report    func(string, ...any)
	active    int
	peak      int
}

func NewAPI(t testing.TB) *API {
	t.Helper()
	return newAPI(t.Cleanup, t.Errorf)
}

func newAPI(cleanup func(func()), report func(string, ...any)) *API {
	fixture := &API{mux: http.NewServeMux(), report: report}
	fixture.server = httptest.NewServer(http.HandlerFunc(fixture.serve))
	expected, err := url.Parse(fixture.server.URL)
	if err != nil {
		panic("invalid httptest URL")
	}
	fixture.transport = &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != expected.Host {
				report("blocked unexpected fixture network destination")
				return nil, errors.New("fixture transport blocked unexpected destination")
			}
			return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, address)
		},
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     10 * time.Second,
	}
	cleanup(func() {
		fixture.transport.CloseIdleConnections()
		fixture.server.Close()
	})
	return fixture
}

func (a *API) URL() string { return a.server.URL + "/v1" }

// Handle uses Go's method-aware ServeMux patterns, including named path values.
// Unregistered methods/paths fail the owning test, not just the HTTP request.
func (a *API) Handle(method, path string, handler http.HandlerFunc) {
	a.mux.HandleFunc(method+" "+path, handler)
}

func (a *API) serve(w http.ResponseWriter, request *http.Request) {
	var body []byte
	if request.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(request.Body, maximumRequestBytes+1))
		_ = request.Body.Close()
		if err != nil || len(body) > maximumRequestBytes {
			a.report("fixture request body exceeded its bound or could not be read")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	header := request.Header.Clone()
	// Handlers can assert the original header; generic record dumps cannot
	// inadvertently print a provider credential or cookie.
	for _, key := range []string{"Authorization", "Cookie", "Proxy-Authorization"} {
		if header.Get(key) != "" {
			header.Set(key, "[redacted]")
		}
	}
	a.mu.Lock()
	index := len(a.records)
	a.active++
	a.peak = max(a.peak, a.active)
	a.records = append(a.records, Record{
		Started: time.Now(),
		Method:  request.Method, Path: request.URL.Path, RawQuery: request.URL.RawQuery,
		Header: header, Body: slices.Clone(body),
	})
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.records[index].Finished = time.Now()
		a.active--
	}()
	if _, pattern := a.mux.Handler(request); pattern == "" {
		a.report("unexpected Management API fixture request: method/path is not registered")
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	a.mux.ServeHTTP(w, request)
}

func (a *API) Records() []Record {
	a.mu.Lock()
	defer a.mu.Unlock()
	records := slices.Clone(a.records)
	for i := range records {
		records[i].Header = records[i].Header.Clone()
		records[i].Body = slices.Clone(records[i].Body)
	}
	return records
}

// PeakRequests measures fixture handler overlap, not client body consumption.
// RequestProbe supplies the complementary client-side open-body measurement.
func (a *API) PeakRequests() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.peak
}

func (a *API) WriteCount() int {
	count := 0
	for _, record := range a.Records() {
		if record.Method != http.MethodGet && record.Method != http.MethodHead {
			count++
		}
	}
	return count
}

type guardedTransport struct{ api *API }

func (transport guardedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	expected := transport.api.server.URL
	if request.URL == nil || request.URL.User != nil ||
		request.URL.Scheme+"://"+request.URL.Host != expected ||
		(request.Host != "" && request.Host != request.URL.Host) {
		transport.api.report("blocked request outside the allowed local fixture origin")
		return nil, errors.New("fixture transport blocked request outside its allowed origin")
	}
	return transport.api.transport.RoundTrip(request)
}

func (a *API) Transport() http.RoundTripper { return guardedTransport{a} }

func (a *API) Client() *http.Client {
	return &http.Client{
		Transport: a.Transport(), Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			a.report("blocked unexpected fixture redirect")
			return errors.New("fixture redirects are not followed")
		},
	}
}

func (a *API) Options(token string) management.Options {
	endpoint := a.URL()
	return management.Options{
		AccessToken: &token, Endpoint: &endpoint, InsecureDevelopment: true,
		Transport: a.Transport(),
	}
}
