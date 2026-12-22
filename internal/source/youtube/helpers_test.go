// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// roundTripFunc sends a request.
type roundTripFunc func(req *http.Request) (*http.Response, error)

// testKey is the key of the tests' sources.
const testKey = "youtube:1"

// errNoNetwork is what a test's client returns for every request when the test has no server.
var errNoNetwork = errors.New("the test reaches no network")

// RoundTrip sends the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the function's failure.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// redirectClient returns a client that sends every request to one server, whatever host the request
// names. The tests can then name YouTube's hosts and contact none of them.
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

// audioFixturePath returns the absolute path of an audio fixture of the seek package, for the fake
// to print.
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

// newTestSource returns a source that runs the fake and fetches from server.
//
// Parameters:
//   - t: the test.
//   - yt: the fake yt-dlp.
//   - server: the media server, or nil for a client that fails every request.
//
// Returns:
//   - *service: the source, keyed youtube:1.
func newTestSource(t *testing.T, yt *ytdlptest.Fake, server *youtubetest.Media) *service {
	t.Helper()

	return newService(yt.Runner(), testClient(t, server), testKey, youtubelogin.Login{Cookies: nil, Channel: "", Google: false},
		Endpoints{Google: "", LoopbackMedia: false})
}

// testClient returns the client a test source fetches with. It sends every request to the media
// server, or fails every request when there is none.
//
// Parameters:
//   - t: the test.
//   - server: the media server, or nil for a client that fails every request.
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

// assertCookies checks that a run reads the cookies of a browser and profile.
//
// The run must start with the options every run of [ytdlp.Cookies] for them starts with, the last
// of which are the cookie pair. That package's tests cover where the pair goes in each run.
//
// Parameters:
//   - t: the test.
//   - args: the run's arguments.
//   - spec: the browser and profile, such as "firefox".
func assertCookies(t *testing.T, args []string, spec string) {
	t.Helper()

	// A run's options come first and end with the cookie pair, so they run up to the pair's value.
	ref := ytdlp.Cookies(spec).FirstEntry("https://www.youtube.com/playlist?list=PL1")
	pair := slices.Index(ref, "--cookies-from-browser")
	require.GreaterOrEqual(t, pair, 0, "the run reads cookies: %v", ref)
	require.Less(t, pair+1, len(ref))
	require.Equal(t, spec, ref[pair+1])

	base := ref[:pair+2]
	require.GreaterOrEqual(t, len(args), len(base), "the run starts with the base options: %v", args)
	assert.Equal(t, base, args[:len(base)])
}
