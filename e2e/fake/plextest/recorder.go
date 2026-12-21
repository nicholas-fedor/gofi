// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Request is one request a [Recorder] saw.
type Request struct {
	// URL is the request's address.
	URL *url.URL
	// Token is the X-Plex-Token header, or "".
	Token string
}

// Recorder is a transport that records every request and answers it in memory.
//
// This lets tests list addresses anywhere, public ones included, and check which of them received a
// token. Every host answers /identity as the server with [Machine], except the hosts it was made
// with, which fail to connect.
type Recorder struct {
	// down lists the hosts that fail to connect.
	down map[string]bool
	// requests lists every request, in the order they arrived.
	requests []Request
	// mu guards requests.
	mu sync.Mutex
}

// errRefused is the error of a connection that fails.
var errRefused = errors.New("connection refused")

// NewRecorder returns a recording transport whose down hosts fail to connect.
//
// Parameters:
//   - down: the hosts, with their ports, that fail to connect.
//
// Returns:
//   - *Recorder: the transport.
func NewRecorder(down ...string) *Recorder {
	hosts := make(map[string]bool, len(down))
	for _, host := range down {
		hosts[host] = true
	}

	return &Recorder{down: hosts, requests: nil, mu: sync.Mutex{}}
}

// AssertNoPlainPublicToken fails the test for any request that sent a token over plain http
// to an address that is not a private network IP address.
//
// Parameters:
//   - t: the test.
//   - requests: the requests to check.
func AssertNoPlainPublicToken(t *testing.T, requests []Request) {
	t.Helper()

	for _, req := range requests {
		if req.URL.Scheme == "http" && req.Token != "" && !httpx.PrivateIP(req.URL.Hostname()) {
			t.Errorf("a token went over http to %s", req.URL)
		}
	}
}

// Client returns an HTTP client that sends every request through the recorder.
//
// Returns:
//   - *[http.Client]: the client.
func (r *Recorder) Client() *http.Client {
	return &http.Client{Transport: r, CheckRedirect: nil, Jar: nil, Timeout: 0}
}

// RoundTrip records a request and answers it as the server, or fails for a host that is down.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the answer.
//   - error: a refused connection for a host that is down.
func (r *Recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()

	r.requests = append(r.requests, Request{URL: req.URL, Token: req.Header.Get("X-Plex-Token")})
	r.mu.Unlock()

	if r.down[req.URL.Host] {
		return nil, errRefused
	}

	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Type", "application/json")

	reply(recorder, `{"MediaContainer":{"machineIdentifier":"`+Machine+`"}}`)

	resp := recorder.Result()

	resp.Request = req

	return resp, nil
}

// Sent returns every request so far.
//
// Returns:
//   - []Request: the requests.
func (r *Recorder) Sent() []Request {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.requests)
}
