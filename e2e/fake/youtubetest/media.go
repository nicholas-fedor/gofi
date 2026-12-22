// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtubetest

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Media serves an audio file by byte ranges under any path and records what each request asked for.
// A test can have it refuse, drop, or stall a request.
type Media struct {
	// server is the HTTP server, or nil while [Fake] serves the file through its own.
	server *httptest.Server
	// refused maps a sig value to the status its requests get.
	refused map[string]int
	// data is the file.
	data []byte
	// ranges are the Range headers of the requests, in order.
	ranges []string
	// sigs are the sig values of the requests, in order.
	sigs []string
	// paths are the paths of the requests, in order.
	paths []string
	// cookies are the Cookie headers of the requests, in order.
	cookies []string
	// mu guards everything the requests change.
	mu sync.Mutex
	// cut drops the next response after this many bytes and then is 0.
	cut int
	// stall holds the next response after this many bytes until its request ends and then is 0.
	stall int
	// served is how many requests are answered before refuseStatus refuses the rest, or 0 for none
	// refused that way.
	served int
	// refuseStatus is the status of the requests after the first served.
	refuseStatus int
}

// NewMedia serves data until the test ends.
//
// Parameters:
//   - tb: the test.
//   - data: the file.
//
// Returns:
//   - *Media: the server.
func NewMedia(tb testing.TB, data []byte) *Media {
	tb.Helper()

	media := mediaFile(data)

	media.server = httptest.NewServer(http.HandlerFunc(media.serve))

	tb.Cleanup(media.server.Close)

	return media
}

// mediaFile returns a file to serve, with nothing listening yet.
//
// Parameters:
//   - data: the file.
//
// Returns:
//   - *Media: the file's server, whose handler is its serve method.
func mediaFile(data []byte) *Media {
	return &Media{
		server: nil, refused: map[string]int{}, data: data, ranges: nil, sigs: nil, paths: nil, cookies: nil,
		mu: sync.Mutex{}, cut: 0, stall: 0, served: 0, refuseStatus: 0,
	}
}

// CookieHeaders returns the Cookie headers of the requests so far.
//
// Returns:
//   - []string: the headers, "" for a request without one.
func (m *Media) CookieHeaders() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.cookies...)
}

// DropAfter drops the next response after n bytes of its body.
//
// Parameters:
//   - n: the bytes sent before the connection drops.
func (m *Media) DropAfter(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.cut = n
}

// Refuse answers every request with sig with status.
//
// Parameters:
//   - sig: the sig value.
//   - status: the status, such as 403.
func (m *Media) Refuse(sig string, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.refused[sig] = status
}

// RefuseAfter makes the server answer as many requests as the caller sets, and refuse the rest with
// one status. YouTube now and then refuses a range of a URL it served moments before.
//
// Parameters:
//   - n: how many requests to answer.
//   - status: the status of the rest.
func (m *Media) RefuseAfter(n, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.served, m.refuseStatus = n, status
}

// RequestPaths returns the paths of the requests so far.
//
// Returns:
//   - []string: the paths, in order.
func (m *Media) RequestPaths() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.paths...)
}

// Requests returns the Range headers and sig values of the requests so far.
//
// Returns:
//   - ranges: the Range headers.
//   - sigs: the sig values.
//
//nolint:nonamedreturns // Same-type returns need names.
func (m *Media) Requests() (ranges, sigs []string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.ranges...), append([]string(nil), m.sigs...)
}

// Server returns the HTTP server, whose URL and client reach the file.
//
// Returns:
//   - *[httptest.Server]: the server.
func (m *Media) Server() *httptest.Server {
	return m.server
}

// StallAfter holds the next response after n bytes of its body until its request ends.
//
// Parameters:
//   - n: the bytes sent before the response stalls.
func (m *Media) StallAfter(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.stall = n
}

// serve answers one request.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, which is recorded.
func (m *Media) serve(resp http.ResponseWriter, req *http.Request) {
	sig := req.URL.Query().Get("sig")

	m.mu.Lock()

	m.ranges = append(m.ranges, req.Header.Get("Range"))
	m.sigs = append(m.sigs, sig)
	m.paths = append(m.paths, req.URL.Path)
	m.cookies = append(m.cookies, req.Header.Get("Cookie"))

	status, cut, stall := m.refused[sig], m.cut, m.stall

	m.cut, m.stall = 0, 0

	if m.served > 0 && len(m.ranges) > m.served {
		status = m.refuseStatus
	}

	m.mu.Unlock()

	if status != 0 {
		resp.WriteHeader(status)

		return
	}

	if cut > 0 || stall > 0 {
		m.writePart(resp, req, max(cut, stall))

		if stall > 0 {
			<-req.Context().Done()
		}

		panic(http.ErrAbortHandler)
	}

	http.ServeContent(resp, req, "", time.Time{}, bytes.NewReader(m.data))
}

// writePart answers a range request with fewer bytes than it promises, which leaves the response
// unfinished.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - cut: how many bytes to send.
func (m *Media) writePart(resp http.ResponseWriter, req *http.Request, cut int) {
	first, last := 0, len(m.data)-1

	spec := strings.TrimPrefix(req.Header.Get("Range"), "bytes=")
	if from, to, ok := strings.Cut(spec, "-"); ok {
		first, _ = strconv.Atoi(from) //nolint:errcheck // A bad range starts at 0.
		if to != "" {
			last, _ = strconv.Atoi(to) //nolint:errcheck // A bad range ends at 0.
		}
	}

	last = min(last, len(m.data)-1)

	resp.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, len(m.data)))
	resp.Header().Set("Content-Length", strconv.Itoa(last-first+1))
	resp.WriteHeader(http.StatusPartialContent)

	_, _ = resp.Write(m.data[first:min(first+cut, last+1)]) //nolint:errcheck // The response ends badly on purpose.

	if flusher, ok := resp.(http.Flusher); ok {
		flusher.Flush()
	}
}
