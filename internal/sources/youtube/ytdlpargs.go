// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
)

// runArgs builds the argument lists of one source's runs. Every list is fixed but for the link
// or search term, which comes last, after "--", so it never reads as an option, and for the
// browser and profile of a source that reads the user's browser cookies, which pass as one fixed
// --cookies-from-browser pair before it. The cookies themselves never pass through gofi.
type runArgs struct {
	// cookies is the --cookies-from-browser pair, or nil for a source that reads YouTube as an
	// anonymous viewer.
	cookies []string
}

// The argument lists gofi runs yt-dlp with. The user's yt-dlp configuration is ignored, so no
// option of theirs, such as --exec or --output, changes what yt-dlp prints. Every JavaScript
// runtime yt-dlp supports is enabled, since yt-dlp enables only Deno by default, and it uses the
// first of them it finds, in its own order.
const (
	// audioFormat picks the best audio-only format fetched over plain HTTPS, then over HTTP,
	// then any audio-only format, such as a live stream's HLS, then the best format of all.
	audioFormat = "bestaudio[protocol=https]/bestaudio[protocol=http]/bestaudio/best"
	// mediaTemplate prints the chosen format, with its media URL, its manifest or fragments and
	// its request headers, and the video's details a download from them needs. It names every
	// field it prints, so the cookies yt-dlp keeps with a format never reach gofi.
	mediaTemplate = `{"video":%(.{id,title,extractor,extractor_key,webpage_url,is_live,live_status})j,` +
		`"format":%(.{format_id,url,manifest_url,fragment_base_url,fragments,ext,acodec,vcodec,container,` +
		`protocol,filesize,duration,http_headers,downloader_options})j}`
	// videoTemplate prints a video's metadata, without its formats.
	videoTemplate = `%(.{id,title,track,artist,artists,album,channel,uploader,duration,release_year,` +
		`thumbnails,live_status,availability})j`
	// playlistItems is how many entries of a playlist gofi reads.
	playlistItems = "1:1000"
	// playlistFilter is YouTube's search filter for playlists.
	playlistFilter = "EgIQAw=="
	// searchPage is YouTube's search page.
	searchPage = Home + "/results?search_query="
	// feedPage is the page of the playlists the signed-in user made or saved.
	feedPage = Home + "/feed/playlists"
	// historyPage is the page of the videos the signed-in user watched, newest first.
	historyPage = Home + "/feed/history"
	// socketTimeout is how many seconds yt-dlp waits on a connection before it gives up.
	socketTimeout = "20"
)

// args returns the argument lists of one run of the source. A source that reads the user's
// browser cookies resolves its browser and profile for each run, so the profile's folder is
// read as the computer has it now.
//
// Returns:
//   - runArgs: the arguments.
//   - error: as [browsers.Places.Resolve] returns, naming the browser.
func (s *Source) args() (runArgs, error) {
	if s.login.Cookies == nil {
		return runArgs{cookies: nil}, nil
	}

	spec, err := s.where.Resolve(*s.login.Cookies)
	if err != nil {
		return runArgs{}, fmt.Errorf("read cookies: %w", err)
	}

	return cookieArgs(spec), nil
}

// cookieArgs returns the run arguments of a source that reads the user's browser cookies.
//
// Parameters:
//   - spec: the browser and profile as yt-dlp's option reads them, such as chrome:Profile 1.
//
// Returns:
//   - runArgs: the arguments, each list with the --cookies-from-browser pair.
func cookieArgs(spec string) runArgs {
	return runArgs{cookies: []string{"--cookies-from-browser", spec}}
}

// base returns the options every run that reaches YouTube starts with, then the cookie pair of a
// source that reads the user's browser cookies.
//
// Returns:
//   - []string: the options, in a new slice.
func (a runArgs) base() []string {
	return slices.Concat([]string{
		"--ignore-config", "--no-warnings", "--no-progress", "--encoding", "utf-8",
		"--socket-timeout", socketTimeout,
		"--js-runtimes", "deno", "--js-runtimes", "node", "--js-runtimes", "quickjs", "--js-runtimes", "bun",
	}, a.cookies)
}

// feed returns the run that lists the playlists the signed-in user made or saved, flat, up to
// the first thousand.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) feed() []string {
	return a.playlist(feedPage)
}

// firstEntry returns the run that lists a playlist flat with its first video alone, for the
// playlist's thumbnail.
//
// Parameters:
//   - page: the playlist's page.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) firstEntry(page string) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-end", "1", "--", page,
	})
}

// pipe returns the run that downloads a video's audio to yt-dlp's output.
//
// Parameters:
//   - page: the video's watch page.
//   - format: the format selector, such as audioFormat or a format ID.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) pipe(page, format string) []string {
	return slices.Concat(a.base(), []string{
		"--no-playlist", "--quiet", "--format", format, "--output", "-", "--", page,
	})
}

// pipeInfo returns the run that downloads a video's audio to yt-dlp's output from the info a
// resolve printed, which it reads on its input, so it skips extracting the video again. The run
// names no link: yt-dlp takes the video from the info, and extracts it again from the info's
// watch page only when the download from the info fails. --abort-on-error makes a refused
// download such a failure, since yt-dlp otherwise only reports it and ends.
//
// Parameters:
//   - format: the format ID, or audioFormat.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) pipeInfo(format string) []string {
	return slices.Concat(a.base(), []string{
		"--no-playlist", "--quiet", "--abort-on-error", "--format", format,
		"--output", "-", "--load-info-json", "-",
	})
}

// playlist returns the run that lists a playlist, a mix or an album flat, up to its first
// thousand entries.
//
// Parameters:
//   - page: the playlist's page.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) playlist(page string) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-items", playlistItems, "--", page,
	})
}

// playlistSearch returns the run that searches YouTube's playlists: the search page with the
// playlist filter, listed flat.
//
// Parameters:
//   - query: the cleaned query.
//   - limit: the most results.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) playlistSearch(query string, limit int) []string {
	page := searchPage + url.QueryEscape(query) + "&sp=" + url.QueryEscape(playlistFilter)

	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-items", "1:" + strconv.Itoa(limit), "--", page,
	})
}

// resolve returns the run that picks a video's audio format and prints its media URL and
// request headers, downloading nothing.
//
// Parameters:
//   - page: the video's watch page.
//   - format: the format selector, such as audioFormat or a format ID.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) resolve(page, format string) []string {
	return slices.Concat(a.base(), []string{
		"--no-playlist", "--format", format, "--print", mediaTemplate, "--", page,
	})
}

// search returns the run that searches YouTube's videos: a flat listing of the results, in
// YouTube's order.
//
// Parameters:
//   - query: the cleaned query.
//   - limit: the most results.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) search(query string, limit int) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--", "ytsearch" + strconv.Itoa(limit) + ":" + query,
	})
}

// video returns the run that prints a video's metadata.
//
// Parameters:
//   - page: the video's watch page.
//
// Returns:
//   - []string: the arguments.
func (a runArgs) video(page string) []string {
	return slices.Concat(a.base(), []string{"--no-playlist", "--print", videoTemplate, "--", page})
}

// probeArgs returns the run that prints yt-dlp's debug header, which names its version and the
// optional libraries it loads, such as yt-dlp-ejs, and reaches nothing. It enables no
// JavaScript runtime, so no runtime runs, and it reads no cookies.
//
// Returns:
//   - []string: the arguments.
func probeArgs() []string {
	return []string{"--ignore-config", "--verbose", "--no-js-runtimes"}
}
