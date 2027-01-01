package testutil

import (
	"io"
	"net/http"
	"slices"
	"sync"
	"time"
)

// RequestPhase deliberately excludes URLs, headers, bodies, and secrets.
type RequestPhase struct {
	Started time.Time
	Headers time.Time
	Closed  time.Time
	Status  int
}

type RequestProbe struct {
	Transport http.RoundTripper
	mu        sync.Mutex
	phases    []RequestPhase
	open      int
	peak      int
}

func (p *RequestProbe) RoundTrip(request *http.Request) (*http.Response, error) {
	p.mu.Lock()
	index := len(p.phases)
	p.phases = append(p.phases, RequestPhase{Started: time.Now()})
	p.open++
	p.peak = max(p.peak, p.open)
	p.mu.Unlock()
	var once sync.Once
	closePhase := func() {
		once.Do(func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.phases[index].Closed = time.Now()
			p.open--
		})
	}
	response, err := p.Transport.RoundTrip(request)
	p.mu.Lock()
	if response != nil {
		p.phases[index].Headers, p.phases[index].Status = time.Now(), response.StatusCode
	}
	p.mu.Unlock()
	if err != nil || response == nil || response.Body == nil {
		closePhase()
	} else {
		response.Body = &probeBody{ReadCloser: response.Body, closePhase: closePhase}
	}
	return response, err
}

func (p *RequestProbe) Snapshot() ([]RequestPhase, int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.phases), p.open, p.peak
}

type probeBody struct {
	io.ReadCloser
	closePhase func()
}

func (b *probeBody) Close() error {
	defer b.closePhase()
	return b.ReadCloser.Close()
}
