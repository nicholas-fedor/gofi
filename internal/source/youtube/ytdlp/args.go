// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"slices"
	"strconv"
)

// Args builds the argument lists of one source's runs.
//
// Every list is fixed but for two parts. The link or search term comes last, after "--", so it
// never reads as an option. The browser and profile of a source that reads the user's browser
// cookies pass as one fixed --cookies-from-browser pair before it.
//
// The cookies themselves never pass through gofi. The zero value reads YouTube as an anonymous
// viewer.
type Args struct {
	// cookies is the --cookies-from-browser pair, or nil for a source that reads YouTube as an
	// anonymous viewer.
	cookies []string
}

// The argument lists gofi runs yt-dlp with. The user's yt-dlp configuration is ignored, so no
// option of theirs, such as --exec or --output, changes what yt-dlp prints. Every JavaScript
// runtime yt-dlp supports is enabled, since yt-dlp enables only Deno by default, and yt-dlp uses
// the first of them it finds, in its own order.
const (
	// bestAudio picks the best audio-only format fetched over plain HTTPS, then over HTTP, then
	// any audio-only format, such as a live stream's HLS, then the best format of all.
	bestAudio = "bestaudio[protocol=https]/bestaudio[protocol=http]/bestaudio/best"
	// mediaTemplate prints the chosen format, with its media URL, the time YouTube starts to serve
	// it, its manifest or fragments, and its request headers, and the video's details a download
	// from them needs, listing each field it prints. It leaves out the cookies yt-dlp keeps with a
	// format.
	mediaTemplate = `{"video":%(.{id,title,extractor,extractor_key,webpage_url,is_live,live_status})j,` +
		`"format":%(.{format_id,url,manifest_url,fragment_base_url,fragments,ext,acodec,vcodec,container,` +
		`protocol,filesize,duration,http_headers,downloader_options,available_at})j}`
	// videoTemplate prints a video's metadata, without its formats.
	videoTemplate = `%(.{id,title,track,artist,artists,album,channel,uploader,duration,release_year,` +
		`thumbnails,live_status,availability})j`
	// playlistItems is how many entries of a playlist gofi reads.
	playlistItems = "1:1000"
	// socketTimeout is how many seconds yt-dlp waits on a connection before it gives up.
	socketTimeout = "20"
)

// Cookies returns the run arguments of a source that reads the user's browser cookies.
//
// Parameters:
//   - spec: the browser and profile as yt-dlp's option reads them, such as chrome:Profile 1.
//
// Returns:
//   - Args: the arguments, each list with the --cookies-from-browser pair.
func Cookies(spec string) Args {
	return Args{cookies: []string{"--cookies-from-browser", spec}}
}

// FirstEntry returns the run that lists a playlist flat with its first video alone, for the
// playlist's thumbnail.
//
// Parameters:
//   - page: the playlist's page.
//
// Returns:
//   - []string: the arguments.
func (a Args) FirstEntry(page string) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-end", "1", "--", page,
	})
}

// Pipe returns the run that downloads a video's audio to yt-dlp's output.
//
// Parameters:
//   - page: the video's watch page.
//   - format: the format ID, or "" for the best audio.
//
// Returns:
//   - []string: the arguments.
func (a Args) Pipe(page, format string) []string {
	return slices.Concat(a.base(), []string{
		"--no-playlist", "--quiet", "--format", selector(format), "--output", "-", "--", page,
	})
}

// PipeInfo returns the run that downloads a video's audio to yt-dlp's output from the info a
// resolve printed.
//
// yt-dlp reads the info on its input, so it skips extracting the video again and the arguments
// include no link. yt-dlp takes the video from the info, and extracts it again from the info's
// watch page only when the download from the info fails. --abort-on-error makes a refused download
// such a failure, since yt-dlp otherwise only reports it and ends.
//
// Parameters:
//   - format: the format ID, or "" for the best audio.
//
// Returns:
//   - []string: the arguments.
func (a Args) PipeInfo(format string) []string {
	return slices.Concat(a.base(), []string{
		"--no-playlist", "--quiet", "--abort-on-error", "--format", selector(format),
		"--output", "-", "--load-info-json", "-",
	})
}

// Playlist returns the run that lists a playlist, a mix, an album, or the user's own playlists
// flat, up to their first thousand entries.
//
// Parameters:
//   - page: the playlist's page.
//
// Returns:
//   - []string: the arguments.
func (a Args) Playlist(page string) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-items", playlistItems, "--", page,
	})
}

// PlaylistSearch returns the run that searches YouTube's playlists, through a search page with the
// playlist filter, listed flat.
//
// Parameters:
//   - page: the search page, with the query and the playlist filter.
//   - limit: the most results.
//
// Returns:
//   - []string: the arguments.
func (a Args) PlaylistSearch(page string, limit int) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--playlist-items", "1:" + strconv.Itoa(limit), "--", page,
	})
}

// Resolve returns the run that picks a video's audio format and prints its media URL and request
// headers, downloading nothing.
//
// Parameters:
//   - page: the video's watch page.
//   - format: the format ID, or "" for the best audio.
//
// Returns:
//   - []string: the arguments.
func (a Args) Resolve(page, format string) []string {
	return slices.Concat(a.base(), []string{
		"--no-playlist", "--format", selector(format), "--print", mediaTemplate, "--", page,
	})
}

// Search returns the run that searches YouTube's videos, through a flat listing of the results in
// YouTube's order.
//
// Parameters:
//   - query: the cleaned query.
//   - limit: the most results.
//
// Returns:
//   - []string: the arguments.
func (a Args) Search(query string, limit int) []string {
	return slices.Concat(a.base(), []string{
		"--flat-playlist", "--dump-single-json", "--", "ytsearch" + strconv.Itoa(limit) + ":" + query,
	})
}

// Video returns the run that prints a video's metadata.
//
// Parameters:
//   - page: the video's watch page.
//
// Returns:
//   - []string: the arguments.
func (a Args) Video(page string) []string {
	return slices.Concat(a.base(), []string{"--no-playlist", "--print", videoTemplate, "--", page})
}

// base returns the options every run that contacts YouTube starts with and then the cookie pair of
// a source that reads the user's browser cookies.
//
// The options stop yt-dlp from reading the user's configuration and from loading the plugins in its
// plugin folders, which run as code inside it.
//
// Returns:
//   - []string: the options, in a new slice.
func (a Args) base() []string {
	return slices.Concat([]string{
		"--ignore-config", "--no-plugin-dirs", "--no-warnings", "--no-progress", "--encoding", "utf-8",
		"--socket-timeout", socketTimeout,
		"--js-runtimes", "deno", "--js-runtimes", "node", "--js-runtimes", "quickjs", "--js-runtimes", "bun",
	}, a.cookies)
}

// selector returns the format selector for a format ID, whether YouTube or yt-dlp gave the ID.
//
// YouTube gives the audio of a video in several languages one ID. yt-dlp numbers those formats, such as
// 251-0 and 251-1, and finds none by the ID alone. The best of them is the language the video was posted
// in. The formats with compressed loudness have drc in their IDs.
//
// Parameters:
//   - format: the format ID, or "" for the best audio.
//
// Returns:
//   - string: the selector.
func selector(format string) string {
	if format == "" {
		return bestAudio
	}

	return format + "/bestaudio[format_id^=" + format + "-][format_id!*=drc]"
}
