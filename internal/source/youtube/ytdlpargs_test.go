// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// argCase is one argument list with the link or term it ends with.
type argCase struct {
	// name names the run.
	name string
	// args are its arguments.
	args []string
	// last is the link or term that ends them.
	last string
}

// argCases returns every argument list that reaches YouTube, built by a.
//
// Parameters:
//   - a: the builder.
//
// Returns:
//   - []argCase: the lists.
func argCases(a runArgs) []argCase {
	return []argCase{
		{name: "search", args: a.search("-x --exec rm", 10), last: "ytsearch10:-x --exec rm"},
		{
			name: "playlist search", args: a.playlistSearch("night drive", 5),
			last: "https://www.youtube.com/results?search_query=night+drive&sp=EgIQAw%3D%3D",
		},
		{name: "playlist", args: a.playlist(links.Home + "/playlist?list=PLx"), last: links.Home + "/playlist?list=PLx"},
		{name: "feed", args: a.feed(), last: links.Home + "/feed/playlists"},
		{name: "video", args: a.video(links.Home + "/watch?v=abcdefghijk"), last: links.Home + "/watch?v=abcdefghijk"},
		{name: "resolve", args: a.resolve(links.Home+"/watch?v=abcdefghijk", "251"), last: links.Home + "/watch?v=abcdefghijk"},
		{name: "pipe", args: a.pipe(links.Home+"/watch?v=abcdefghijk", audioFormat), last: links.Home + "/watch?v=abcdefghijk"},
	}
}

// TestArgs covers every argument list that reaches YouTube:
//   - the user's configuration and plugins are ignored.
//   - every runtime is enabled.
//   - the link or search term comes last, after "--", so a query that starts with a dash never
//     reads as an option.
//   - an anonymous source passes no cookie option.
func TestArgs(t *testing.T) {
	t.Parallel()

	for _, tc := range argCases(runArgs{cookies: nil}) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.GreaterOrEqual(t, len(tc.args), 2)
			assert.Equal(t, "--", tc.args[len(tc.args)-2])
			assert.Equal(t, tc.last, tc.args[len(tc.args)-1])
			assert.Equal(t, "--ignore-config", tc.args[0])
			assert.Equal(t, "--no-plugin-dirs", tc.args[1])
			assert.NotContains(t, tc.args, "--cookies-from-browser")
			assert.NotContains(t, tc.args, "--cookies")

			for _, runtime := range []string{"deno", "node", "quickjs", "bun"} {
				assert.Contains(t, strings.Join(tc.args, " "), "--js-runtimes "+runtime)
			}
		})
	}
}

// TestCookieArgs covers a source that reads the user's browser cookies. Every argument list
// that reaches YouTube carries --cookies-from-browser once, before "--". The browser and profile
// pass as one argument, and no list names a cookie file.
func TestCookieArgs(t *testing.T) {
	t.Parallel()

	cookies, err := browsers.NewCookies("Chrome", "Profile 1")
	require.NoError(t, err)

	for _, tc := range argCases(cookieArgs(cookies.Spec())) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertCookies(t, tc.args, "chrome:Profile 1")
			assert.Equal(t, tc.last, tc.args[len(tc.args)-1])
		})
	}
}

// TestSourceArgs covers a sign-in's cookies reaching every argument list of the source as the
// browser's places resolve them. A browser profile that cannot be found fails every run. A
// source with no cookies carries no cookie option.
func TestSourceArgs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		cookies browsers.Cookies
		want    string
	}{
		{name: "a browser yt-dlp finds itself", cookies: browsers.Cookies{Browser: "vivaldi", Profile: ""}, want: "vivaldi"},
		{
			name: "a named profile", cookies: browsers.Cookies{Browser: "chrome", Profile: "Profile 1"},
			want: "chrome:Profile 1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			src := &Source{login: youtubelogin.Login{Cookies: &tc.cookies, Channel: "", Google: false}, where: browsers.System()}

			args, err := src.args()
			require.NoError(t, err)

			for _, run := range argCases(args) {
				assertCookies(t, run.args, tc.want)
			}
		})
	}

	missing := browsers.Cookies{Browser: "zen", Profile: "Gaming"}
	src := &Source{login: youtubelogin.Login{Cookies: &missing, Channel: "", Google: false}, where: browsers.System()}

	_, err := src.args()
	require.ErrorIs(t, err, browsers.ErrNoProfile)

	src = &Source{login: youtubelogin.Login{Cookies: nil, Channel: "", Google: false}}

	args, err := src.args()
	require.NoError(t, err)
	assert.Nil(t, args.cookies)
}

// TestResolveArgs covers the resolve and the pipe, and the format they keep to. The resolve
// prints the media template and downloads nothing, while the pipe writes to stdout.
func TestResolveArgs(t *testing.T) {
	t.Parallel()

	anonymous := runArgs{cookies: nil}

	resolve := anonymous.resolve(links.Home+"/watch?v=abcdefghijk", "140")
	assert.Equal(t, "140", resolve[slices.Index(resolve, "--format")+1])
	assert.Equal(t, mediaTemplate, resolve[slices.Index(resolve, "--print")+1])
	assert.Contains(t, resolve, "--no-playlist")

	assert.NotContains(t, mediaTemplate, "cookies", "the template never prints the cookies yt-dlp keeps")

	pipe := anonymous.pipe(links.Home+"/watch?v=abcdefghijk", "140")
	assert.Equal(t, "-", pipe[slices.Index(pipe, "--output")+1])
	assert.Equal(t, "140", pipe[slices.Index(pipe, "--format")+1])

	info := cookieArgs("firefox").pipeInfo("140")
	assert.Equal(t, "140", info[slices.Index(info, "--format")+1])
	assert.Equal(t, []string{"--output", "-", "--load-info-json", "-"}, info[len(info)-4:])
	assert.Equal(t, "firefox", info[slices.Index(info, "--cookies-from-browser")+1])
	assert.NotContains(t, info, "--", "the download from the info names no link")
	assert.Contains(t, info, "--abort-on-error", "a refused download extracts the video again")
}

// assertCookies checks that a run's arguments carry the cookie option once, before "--", with
// spec as its one value. They name no cookie file.
//
// Parameters:
//   - t: the test.
//   - args: the run's arguments.
//   - spec: the browser and profile, such as firefox.
func assertCookies(t *testing.T, args []string, spec string) {
	t.Helper()

	end := slices.Index(args, "--")
	require.Positive(t, end, "the run ends with -- and its link: %v", args)

	at := slices.Index(args, "--cookies-from-browser")
	require.GreaterOrEqual(t, at, 0, "the run reads the browser's cookies: %v", args)
	assert.Less(t, at+1, end)
	assert.Equal(t, spec, args[at+1])
	assert.Equal(t, 1, countOf(args, "--cookies-from-browser"))
	assert.NotContains(t, args, "--cookies")
}

// countOf counts how often a text is among a run's arguments.
//
// Parameters:
//   - args: the arguments.
//   - text: the text.
//
// Returns:
//   - int: the count.
func countOf(args []string, text string) int {
	count := 0

	for _, arg := range args {
		if arg == text {
			count++
		}
	}

	return count
}
