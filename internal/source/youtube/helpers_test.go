// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"net/http"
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

// testKey is the key of the tests' sources.
const testKey = "youtube:1"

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
		Endpoints{YouTube: "", Google: "", LoopbackMedia: false})
}

// newAnsweredSource returns a source of an anonymous viewer that a fake of YouTube itself answers.
//
// Parameters:
//   - t: the test.
//   - runner: runs yt-dlp.
//   - api: the fake.
//   - server: the media server.
//
// Returns:
//   - *service: the source, keyed youtube:1.
func newAnsweredSource(
	t *testing.T, runner *ytdlp.Runner, api *youtubetest.API, server *youtubetest.Media,
) *service {
	t.Helper()

	return newService(runner, testClient(t, server), testKey, youtubelogin.Login{Cookies: nil, Channel: "", Google: false},
		Endpoints{YouTube: api.URL(), Google: "", LoopbackMedia: false})
}

// workingRules returns the answers of a yt-dlp that works for a source's check, which asks for its version
// and resolves a video.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []ytdlptest.Rule: the answers.
func workingRules(t *testing.T) []ytdlptest.Rule {
	t.Helper()

	return []ytdlptest.Rule{
		{Match: "--version", Stdout: "2026.08.19\n"},
		{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", 0)},
	}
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

	if server == nil {
		return youtubetest.Offline()
	}

	return youtubetest.Redirect(t, server.Server())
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
