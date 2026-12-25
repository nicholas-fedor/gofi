// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpxtest

import (
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Request is one request a [Recorder] got.
type Request struct {
	// Header holds the request's headers.
	Header http.Header
	// Method is the HTTP method.
	Method string
	// Target is the request's path and query.
	Target string
	// Body is the request's body.
	Body string
}

// Recorder is a plain http server that records every request it gets and answers each with an
// empty JSON object.
type Recorder struct {
	// server serves the requests.
	server *httptest.Server
	// got holds the requests, oldest first.
	got []Request
	// mu guards got.
	mu sync.Mutex
}

// Transport is an [http.RoundTripper] that serves each request with a handler, in memory.
//
// Tests in a synctest bubble use it, because time there stands still while a goroutine waits on a
// network connection. The handler gets a copy of the request whose body is never nil. The response
// has the handler's status, headers, and body, and its Request field is the request it was made
// for. A [httptrace.ClientTrace] in the request's context hears of the response's first byte.
type Transport struct {
	// Handler serves the requests.
	Handler http.Handler
}

// RoundTripFunc is a function that serves as an [http.RoundTripper].
type RoundTripFunc func(req *http.Request) (*http.Response, error)

var (
	_ http.RoundTripper = Transport{}
	_ http.RoundTripper = RoundTripFunc(nil)
)

// NewRecorder starts a recorder, which stops when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Recorder: the recorder.
func NewRecorder(t *testing.T) *Recorder {
	t.Helper()

	rec := &Recorder{server: nil, got: nil, mu: sync.Mutex{}}

	rec.server = httptest.NewServer(http.HandlerFunc(rec.serve))
	t.Cleanup(rec.server.Close)

	return rec
}

// NewRedirect starts a plain http server that answers every request with a redirect of status to
// target followed by the request's path and query, until the test ends.
//
// Parameters:
//   - t: the test.
//   - target: the address redirected to, such as a [Recorder]'s URL.
//   - status: the redirect status, such as [http.StatusFound] or [http.StatusTemporaryRedirect].
//
// Returns:
//   - *[httptest.Server]: the server.
func NewRedirect(t *testing.T, target string, status int) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(redirect(target, status))
	t.Cleanup(server.Close)

	return server
}

// NewTLSRedirect is [NewRedirect] over https. The client of the server it returns accepts the
// server's certificate.
//
// Parameters:
//   - t: the test.
//   - target: the address redirected to, such as a [Recorder]'s URL.
//   - status: the redirect status.
//
// Returns:
//   - *[httptest.Server]: the server.
func NewTLSRedirect(t *testing.T, target string, status int) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(redirect(target, status))
	t.Cleanup(server.Close)

	return server
}

// Carried reports whether any request had the secret in its target, a header, or its body.
//
// Parameters:
//   - secret: the credential to look for.
//
// Returns:
//   - bool: whether a request held it.
func (r *Recorder) Carried(secret string) bool {
	return slices.ContainsFunc(r.Requests(), func(req Request) bool {
		if strings.Contains(req.Target, secret) || strings.Contains(req.Body, secret) {
			return true
		}

		for _, values := range req.Header {
			if slices.ContainsFunc(values, func(value string) bool { return strings.Contains(value, secret) }) {
				return true
			}
		}

		return false
	})
}

// Requests returns the requests so far, oldest first.
//
// Returns:
//   - []Request: copies of the requests.
func (r *Recorder) Requests() []Request {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.got)
}

// URL returns the recorder's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234.
func (r *Recorder) URL() string {
	return r.server.URL
}

// RoundTrip serves one request with the handler and closes the request's body.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the handler's response.
//   - error: always nil.
func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	served := req.Clone(req.Context())
	if served.Body == nil {
		served.Body = http.NoBody
	}

	recorder := httptest.NewRecorder()
	t.Handler.ServeHTTP(recorder, served)

	_ = served.Body.Close()

	resp := recorder.Result()

	resp.Request = req

	trace := httptrace.ContextClientTrace(req.Context())
	if trace != nil && trace.GotFirstResponseByte != nil {
		trace.GotFirstResponseByte()
	}

	return resp, nil
}

// RoundTrip sends one request through the function.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the function's response.
//   - error: the function's failure.
func (f RoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// serve records a request and answers it with an empty JSON object. A body it cannot read is
// recorded as far as it was read, which is all the leak checks look at.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (r *Recorder) serve(resp http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body) //nolint:errcheck // A partial body is still worth checking for a leak.

	r.mu.Lock()

	r.got = append(r.got, Request{
		Header: maps.Clone(req.Header), Method: req.Method, Target: req.URL.RequestURI(), Body: string(body),
	})
	r.mu.Unlock()

	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write([]byte("{}")) //nolint:errcheck // The client side of the test reports a failed write.
}

// redirect returns a handler that redirects every request to target followed by its path and
// query.
//
// Parameters:
//   - target: the address redirected to.
//   - status: the redirect status.
//
// Returns:
//   - [http.Handler]: the handler.
func redirect(target string, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		//nolint:gosec // Redirecting each request elsewhere, query and all, is what the test server is for.
		http.Redirect(w, req, strings.TrimRight(target, "/")+req.URL.RequestURI(), status)
	})
}
