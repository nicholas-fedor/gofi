// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/ytdlptest"
)

// mediaServer serves an audio file by byte ranges under any path, as YouTube's media hosts do,
// and records what each request asked for.
type mediaServer struct {
	// server is the HTTP server.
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
	// cut drops the next response after this many bytes, then is 0.
	cut int
	// stall holds the next response after this many bytes until its request ends, then is 0.
	stall int
	// served is how many requests are answered before refuseStatus refuses the rest, or 0 for
	// none refused that way.
	served int
	// refuseStatus is the status of the requests after the first served.
	refuseStatus int
}

// roundTripFunc sends a request, as an [http.RoundTripper] does.
type roundTripFunc func(req *http.Request) (*http.Response, error)

// testKey is the key the tests' sources carry.
const testKey = "youtube:1"

// errNoNetwork is what a test's client returns for every request when the test has no server.
var errNoNetwork = errors.New("the test reaches no network")

// RoundTrip sends the request.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// newMediaServer serves data until the test ends.
//
// Parameters:
//   - t: the test.
//   - data: the file.
//
// Returns:
//   - *mediaServer: the server.
func newMediaServer(t *testing.T, data []byte) *mediaServer {
	t.Helper()

	media := &mediaServer{refused: map[string]int{}, data: data}
	media.server = httptest.NewServer(http.HandlerFunc(media.serve))

	t.Cleanup(media.server.Close)

	return media
}

// refuse answers every request with sig with status.
//
// Parameters:
//   - sig: the sig value.
//   - status: the status, such as 403.
func (m *mediaServer) refuse(sig string, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.refused[sig] = status
}

// refuseAfter answers the first n requests and refuses the rest with status, as YouTube now and
// then refuses a range of a URL it has just served.
//
// Parameters:
//   - n: how many requests to answer.
//   - status: the status of the rest.
func (m *mediaServer) refuseAfter(n, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.served, m.refuseStatus = n, status
}

// dropAfter drops the next response after n bytes of its body.
//
// Parameters:
//   - n: the bytes sent before the connection drops.
func (m *mediaServer) dropAfter(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.cut = n
}

// stallAfter holds the next response after n bytes of its body until its request ends, as a
// connection that stops sending does.
//
// Parameters:
//   - n: the bytes sent before the response stalls.
func (m *mediaServer) stallAfter(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.stall = n
}

// requests returns the Range headers and sig values of the requests so far.
//
// Returns:
//   - []string: the Range headers.
//   - []string: the sig values.
func (m *mediaServer) requests() ([]string, []string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.ranges...), append([]string(nil), m.sigs...)
}

// cookieHeaders returns the Cookie headers of the requests so far.
//
// Returns:
//   - []string: the headers, "" for a request without one, in order.
func (m *mediaServer) cookieHeaders() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.cookies...)
}

// requestPaths returns the paths of the requests so far.
//
// Returns:
//   - []string: the paths, in order.
func (m *mediaServer) requestPaths() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]string(nil), m.paths...)
}

// serve answers one request.
func (m *mediaServer) serve(resp http.ResponseWriter, req *http.Request) {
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
		m.serveCut(resp, req, max(cut, stall), stall > 0)

		return
	}

	http.ServeContent(resp, req, "", time.Time{}, bytes.NewReader(m.data))
}

// serveCut answers a range request with fewer bytes than it promises. Then it drops the
// connection, or holds it until the request ends when it stalls.
func (m *mediaServer) serveCut(resp http.ResponseWriter, req *http.Request, cut int, stall bool) {
	first, last := 0, len(m.data)-1

	spec := strings.TrimPrefix(req.Header.Get("Range"), "bytes=")
	if from, to, ok := strings.Cut(spec, "-"); ok {
		first, _ = strconv.Atoi(from)
		if to != "" {
			last, _ = strconv.Atoi(to)
		}
	}

	last = min(last, len(m.data)-1)

	resp.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, len(m.data)))
	resp.Header().Set("Content-Length", strconv.Itoa(last-first+1))
	resp.WriteHeader(http.StatusPartialContent)
	_, _ = resp.Write(m.data[first:min(first+cut, last+1)])

	if flusher, ok := resp.(http.Flusher); ok {
		flusher.Flush()
	}

	if stall {
		<-req.Context().Done()
	}

	panic(http.ErrAbortHandler)
}

// redirectClient returns a client that sends every request to server, whatever host it
// names, so the tests name YouTube's hosts and reach none of them.
//
// Parameters:
//   - t: the test.
//   - server: the server.
//
// Returns:
//   - *http.Client: the client.
func redirectClient(t *testing.T, server *httptest.Server) *http.Client {
	t.Helper()

	target, err := url.Parse(server.URL)
	require.NoError(t, err)

	base := server.Client().Transport

	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		sent := req.Clone(req.Context())
		sent.URL.Scheme, sent.URL.Host, sent.Host = target.Scheme, target.Host, ""

		return base.RoundTrip(sent)
	})}
}

// fixture reads a file of testdata.
//
// Parameters:
//   - t: the test.
//   - name: the file name.
//
// Returns:
//   - []byte: the file.
func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return data
}

// audioFixture reads an audio fixture of the seek package, which keeps the files laid out as
// YouTube's audio formats are.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file.
func audioFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(audioFixturePath(t, name))
	require.NoError(t, err)

	return data
}

// audioFixturePath returns the absolute path of an audio fixture of the seek package, for the
// fake to print.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - string: the path.
func audioFixturePath(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("..", "..", "stream", "seek", "testdata", name))
	require.NoError(t, err)
	require.FileExists(t, path)

	return path
}

// fixturePath returns the absolute path of a file of testdata, for the fake to print.
//
// Parameters:
//   - t: the test.
//   - name: the file name.
//
// Returns:
//   - string: the path.
func fixturePath(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("testdata", name))
	require.NoError(t, err)

	return path
}

// resolveOutput returns what yt-dlp prints for a resolve through the media template.
//
// Parameters:
//   - t: the test.
//   - ext: the format's extension, such as webm.
//   - size: the file's size, or 0 when unknown.
//
// Returns:
//   - string: the output, whose URL names a media host and carries sig={{n}}, the run's number.
func resolveOutput(t *testing.T, ext string, size int) string {
	t.Helper()

	return resolveLine(t, resolvedFormat(ext, size))
}

// resolvedFormat returns the format a resolve prints, for a test to change before it is printed
// in a resolve of the test video.
//
// Parameters:
//   - ext: the format's extension, such as webm.
//   - size: the file's size, or 0 when unknown.
//
// Returns:
//   - map[string]any: the format, whose URL names a media host and carries sig={{n}}.
func resolvedFormat(ext string, size int) map[string]any {
	format := map[string]any{
		"format_id": "251", "url": "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&sig={{n}}",
		"ext": ext, "acodec": "opus", "vcodec": "none", "container": ext + "_dash", "protocol": "https",
		"duration": 45.0,
		"http_headers": map[string]string{
			"User-Agent": "Mozilla/5.0 (fake)", "Accept": "*/*", "Accept-Language": "en-us,en;q=0.5",
			"Sec-Fetch-Mode": "navigate",
		},
		"downloader_options": map[string]int{"http_chunk_size": 10 << 20},
	}

	if size > 0 {
		format["filesize"] = size
	}

	return format
}

// resolveLine prints a resolve of the test video with format, as the media template does.
//
// Parameters:
//   - t: the test.
//   - format: the format.
//
// Returns:
//   - string: the output line.
func resolveLine(t *testing.T, format map[string]any) string {
	t.Helper()

	video := map[string]any{
		"id": "dQw4w9WgXcQ", "title": "Never Gonna", "extractor": "youtube", "extractor_key": "Youtube",
		"webpage_url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "is_live": false, "live_status": "not_live",
	}

	data, err := json.Marshal(map[string]any{"video": video, "format": format})
	require.NoError(t, err)

	return string(data) + "\n"
}

// newTestSource returns a source that runs the fake and fetches from server.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - server: the media server, or nil for a client that reaches nothing.
//
// Returns:
//   - *Source: the source, keyed youtube:1.
func newTestSource(t *testing.T, yt *ytdlptest.Fake, server *mediaServer) *Source {
	t.Helper()

	return New(yt.Runner(), testClient(t, server), testKey)
}

// testClient returns the client a test source fetches with: one that sends every request to
// server, or one that reaches nothing.
//
// Parameters:
//   - t: the test.
//   - server: the media server, or nil for a client that reaches nothing.
//
// Returns:
//   - *http.Client: the client.
func testClient(t *testing.T, server *mediaServer) *http.Client {
	t.Helper()

	if server != nil {
		return redirectClient(t, server.server)
	}

	return &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errNoNetwork
	})}
}
