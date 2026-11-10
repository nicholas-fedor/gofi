// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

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
func newTestSource(t *testing.T, yt *ytdlptest.Fake, server *youtubetest.Media) *Source {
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
func testClient(t *testing.T, server *youtubetest.Media) *http.Client {
	t.Helper()

	if server != nil {
		return redirectClient(t, server.Server())
	}

	return &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errNoNetwork
	})}
}

// assertCookies checks that a run reads the browser cookies of spec: it starts with the options
// [ytdlp.Cookies] gives spec, which end with the cookie pair. The tests of ytdlp cover where the
// pair goes in each run.
//
// Parameters:
//   - t: the test.
//   - args: the run's arguments.
//   - spec: the browser and profile, such as firefox.
func assertCookies(t *testing.T, args []string, spec string) {
	t.Helper()

	base := ytdlp.Cookies(spec).Base()
	require.GreaterOrEqual(t, len(args), len(base), "the run starts with the base options: %v", args)
	assert.Equal(t, base, args[:len(base)])
}
