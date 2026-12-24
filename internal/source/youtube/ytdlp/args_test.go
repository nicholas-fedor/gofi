// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"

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
func argCases(a Args) []argCase {
	return []argCase{
		{name: "search", args: a.Search("-x --exec rm", 10), last: "ytsearch10:-x --exec rm"},
		{
			name: "playlist search", args: a.PlaylistSearch(links.PlaylistSearchPage("night drive"), 5),
			last: "https://www.youtube.com/results?search_query=night+drive&sp=EgIQAw%3D%3D",
		},
		{name: "playlist", args: a.Playlist(links.Home + "/playlist?list=PLx"), last: links.Home + "/playlist?list=PLx"},
		{name: "feed", args: a.Playlist(links.FeedPage), last: links.Home + "/feed/playlists"},
		{name: "video", args: a.Video(links.Home + "/watch?v=abcdefghijk"), last: links.Home + "/watch?v=abcdefghijk"},
		{name: "resolve", args: a.Resolve(links.Home+"/watch?v=abcdefghijk", "251"), last: links.Home + "/watch?v=abcdefghijk"},
		{name: "pipe", args: a.Pipe(links.Home+"/watch?v=abcdefghijk", ""), last: links.Home + "/watch?v=abcdefghijk"},
	}
}

// TestArgs covers the argument lists of the runs that contact YouTube:
//   - the user's configuration and plugins are ignored.
//   - every runtime is enabled.
//   - the link or search term comes last, after "--", so a query that starts with a dash never
//     reads as an option.
//   - an anonymous source passes no cookie option.
func TestArgs(t *testing.T) {
	t.Parallel()

	for _, tc := range argCases(Args{cookies: nil}) {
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

// TestCookieArgs covers a source that reads the user's browser cookies. Each argument list of a run
// that contacts YouTube has --cookies-from-browser once, before "--". The browser and profile pass
// as one argument, and the lists leave out the option for a cookie file.
func TestCookieArgs(t *testing.T) {
	t.Parallel()

	cookies, err := browsers.NewCookies("Chrome", "Profile 1")
	require.NoError(t, err)

	for _, tc := range argCases(Cookies(cookies.Spec())) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertCookies(t, tc.args, "chrome:Profile 1")
			assert.Equal(t, tc.last, tc.args[len(tc.args)-1])
		})
	}
}

// TestResolveArgs covers the resolve and the pipe, and the format they keep to. The resolve prints
// the media template and downloads nothing, while the pipe writes to stdout. Each also finds the format
// when yt-dlp numbers it, as it does for a video in several languages. Without an ID, each takes the best
// audio.
func TestResolveArgs(t *testing.T) {
	t.Parallel()

	const numbered = "140/bestaudio[format_id^=140-][format_id!*=drc]"

	anonymous := Args{cookies: nil}

	resolve := anonymous.Resolve(links.Home+"/watch?v=abcdefghijk", "140")
	assert.Equal(t, numbered, resolve[slices.Index(resolve, "--format")+1])
	assert.Equal(t, mediaTemplate, resolve[slices.Index(resolve, "--print")+1])
	assert.Contains(t, resolve, "--no-playlist")

	assert.Contains(t, mediaTemplate, "available_at", "gofi waits for the URL")
	assert.NotContains(t, mediaTemplate, "cookies", "the template never prints the cookies yt-dlp keeps")

	pipe := anonymous.Pipe(links.Home+"/watch?v=abcdefghijk", "140")
	assert.Equal(t, "-", pipe[slices.Index(pipe, "--output")+1])
	assert.Equal(t, numbered, pipe[slices.Index(pipe, "--format")+1])

	for _, best := range [][]string{
		anonymous.Resolve(links.Home+"/watch?v=abcdefghijk", ""), anonymous.Pipe(links.Home+"/watch?v=abcdefghijk", ""),
		anonymous.PipeInfo(""),
	} {
		assert.Equal(t, bestAudio, best[slices.Index(best, "--format")+1])
	}

	info := Cookies("firefox").PipeInfo("140")
	assert.Equal(t, numbered, info[slices.Index(info, "--format")+1])
	assert.Equal(t, []string{"--output", "-", "--load-info-json", "-"}, info[len(info)-4:])
	assert.Equal(t, "firefox", info[slices.Index(info, "--cookies-from-browser")+1])
	assert.NotContains(t, info, "--", "the download from the info names no link")
	assert.Contains(t, info, "--abort-on-error", "a refused download extracts the video again")
}

// assertCookies checks that a run's arguments have the cookie option once, before "--", with the
// browser and profile as its one value. They leave out the option for a cookie file.
//
// Parameters:
//   - t: the test.
//   - args: the run's arguments.
//   - spec: the browser and profile, such as "firefox".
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
