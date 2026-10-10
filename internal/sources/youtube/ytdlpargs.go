// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"net/url"
	"slices"
	"strconv"
)

// The argument lists gofi runs yt-dlp with. Every list is fixed but for the link or search
// term, which comes last, after "--", so it never reads as an option. The user's yt-dlp
// configuration is ignored, so no option of theirs, such as --exec or --output, changes what
// yt-dlp prints. Every JavaScript runtime yt-dlp supports is enabled, since yt-dlp enables only
// Deno by default, and it uses the first of them it finds, in its own order.
const (
	// audioFormat picks the best audio-only format fetched over plain HTTPS, then over HTTP,
	// then any audio-only format, such as a live stream's HLS, then the best format of all.
	audioFormat = "bestaudio[protocol=https]/bestaudio[protocol=http]/bestaudio/best"
	// mediaTemplate prints the chosen format, with its media URL and request headers, and
	// whether yt-dlp holds cookies for the URL, without printing the cookies themselves.
	mediaTemplate = `{"format":%(.{format_id,url,ext,acodec,container,protocol,filesize,duration,` +
		`http_headers,downloader_options})j,"cookies":%(cookies&true|false)s}`
	// videoTemplate prints a video's metadata, without its formats.
	videoTemplate = `%(.{id,title,track,artist,artists,album,channel,uploader,duration,release_year,` +
		`thumbnails,live_status,availability})j`
	// playlistItems is how many entries of a playlist gofi reads.
	playlistItems = "1:1000"
	// playlistFilter is YouTube's search filter for playlists.
	playlistFilter = "EgIQAw=="
	// searchPage is YouTube's search page.
	searchPage = Home + "/results?search_query="
	// socketTimeout is how many seconds yt-dlp waits on a connection before it gives up.
	socketTimeout = "20"
)

// baseArgs returns the options every run that reaches YouTube starts with.
//
// Returns:
//   - []string: the options, in a new slice.
func baseArgs() []string {
	return []string{
		"--ignore-config", "--no-warnings", "--no-progress", "--encoding", "utf-8",
		"--socket-timeout", socketTimeout,
		"--js-runtimes", "deno", "--js-runtimes", "node", "--js-runtimes", "quickjs", "--js-runtimes", "bun",
	}
}

// searchArgs returns the run that searches YouTube's videos: a flat listing of the results,
// in YouTube's order.
//
// Parameters:
//   - query: the cleaned query.
//   - limit: the most results.
//
// Returns:
//   - []string: the arguments.
func searchArgs(query string, limit int) []string {
	return slices.Concat(baseArgs(), []string{
		"--flat-playlist", "--dump-single-json", "--", "ytsearch" + strconv.Itoa(limit) + ":" + query,
	})
}

// playlistSearchArgs returns the run that searches YouTube's playlists: the search page with
// the playlist filter, listed flat.
//
// Parameters:
//   - query: the cleaned query.
//   - limit: the most results.
//
// Returns:
//   - []string: the arguments.
func playlistSearchArgs(query string, limit int) []string {
	page := searchPage + url.QueryEscape(query) + "&sp=" + url.QueryEscape(playlistFilter)

	return slices.Concat(baseArgs(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-items", "1:" + strconv.Itoa(limit), "--", page,
	})
}

// playlistArgs returns the run that lists a playlist, a mix or an album flat, up to its first
// thousand entries.
//
// Parameters:
//   - page: the playlist's page.
//
// Returns:
//   - []string: the arguments.
func playlistArgs(page string) []string {
	return slices.Concat(baseArgs(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-items", playlistItems, "--", page,
	})
}

// videoArgs returns the run that prints a video's metadata.
//
// Parameters:
//   - page: the video's watch page.
//
// Returns:
//   - []string: the arguments.
func videoArgs(page string) []string {
	return slices.Concat(baseArgs(), []string{"--no-playlist", "--print", videoTemplate, "--", page})
}

// resolveArgs returns the run that picks a video's audio format and prints its media URL and
// request headers, downloading nothing.
//
// Parameters:
//   - page: the video's watch page.
//   - format: the format selector, such as audioFormat or a format ID.
//
// Returns:
//   - []string: the arguments.
func resolveArgs(page, format string) []string {
	return slices.Concat(baseArgs(), []string{
		"--no-playlist", "--format", format, "--print", mediaTemplate, "--", page,
	})
}

// pipeArgs returns the run that downloads a video's audio to yt-dlp's output.
//
// Parameters:
//   - page: the video's watch page.
//   - format: the format selector, such as audioFormat or a format ID.
//
// Returns:
//   - []string: the arguments.
func pipeArgs(page, format string) []string {
	return slices.Concat(baseArgs(), []string{
		"--no-playlist", "--quiet", "--format", format, "--output", "-", "--", page,
	})
}

// probeArgs returns the run that prints yt-dlp's debug header, which names its version and the
// optional libraries it loads, such as yt-dlp-ejs, and reaches nothing. It enables no
// JavaScript runtime, so no runtime runs.
//
// Returns:
//   - []string: the arguments.
func probeArgs() []string {
	return []string{"--ignore-config", "--verbose", "--no-js-runtimes"}
}
