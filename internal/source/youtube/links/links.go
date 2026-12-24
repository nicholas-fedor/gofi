// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package links

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Target is what a YouTube link names, which is a video, a playlist, or a video in a playlist or
// mix.
type Target struct {
	// Video is the video ID, or "".
	Video string
	// Playlist is the playlist, mix, or album ID, or "".
	Playlist string
	// music reports whether the link is a YouTube Music one, whose pages give music metadata.
	music bool
}

// YouTube's addresses.
const (
	// Home is the address of YouTube, which a YouTube account records.
	Home = "https://www.youtube.com"
	// searchPage is YouTube's search page, which the query follows.
	searchPage = Home + "/results?search_query="
	// PlaylistFilter is YouTube's search filter for playlists.
	PlaylistFilter = "EgIQAw=="
	// FeedPage is the page of the playlists the signed-in user made or saved.
	FeedPage = Home + "/feed/playlists"
	// historyPage is the page of the videos the signed-in user watched, newest first.
	historyPage = Home + "/feed/history"
	// musicHome is the address of YouTube Music.
	musicHome = "https://music.youtube.com"
	// AlbumPrefix starts the browse ID of a YouTube Music album.
	AlbumPrefix = "MPRE"
	// PlaylistPrefix starts the browse ID of a playlist's page, where PL… is VLPL….
	PlaylistPrefix = "VL"
	// queryLimit is the most runes of a search query gofi sends.
	queryLimit = 200
)

// The playlists YouTube keeps for every signed-in account, which a listing of its playlists starts
// with.
const (
	// LikedMusic is the ID of the songs the user liked in YouTube Music.
	LikedMusic = "LM"
	// LikedVideos is the ID of the videos the user liked on YouTube.
	LikedVideos = "LL"
	// WatchLater is the ID of the videos the user saved to watch later, which only browser cookies
	// reach, since the Data API leaves it empty.
	WatchLater = "WL"
	// History is the ref of the videos the user watched. It is YouTube's browse ID for the history
	// page, which has no playlist ID. It is read only with browser cookies, since the Data API has
	// no history.
	History = "FEhistory"
)

var (
	// errNotYouTube is returned for a link that is not a YouTube or YouTube Music link to a video
	// or playlist.
	errNotYouTube = errors.New("not a YouTube video or playlist link")
	// errBadRef is returned for a ref that is not a YouTube video or playlist ID.
	errBadRef = errors.New("not a YouTube video or playlist ID")
	// VideoID is the form of a video ID.
	VideoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	// PlaylistID is the form of a playlist, mix, or album ID.
	PlaylistID = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)
)

// IsLink reports whether a text is an http or https link, so a command can tell a link it passes on
// from a file path.
//
// Parameters:
//   - text: the text, such as a command argument.
//
// Returns:
//   - bool: whether the text starts with http:// or https://.
func IsLink(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))

	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// Parse reads what a YouTube link names. Only links on "youtube.com", "www.youtube.com",
// "m.youtube.com", "music.youtube.com", and "youtu.be" are taken, so yt-dlp is never asked to fetch
// any other site.
//
// Parameters:
//   - raw: the link, such as https://youtu.be/dQw4w9WgXcQ.
//
// Returns:
//   - Target: the video, the playlist, or both.
//   - error: an error for a link that is not a YouTube or YouTube Music link to a video or
//     playlist.
func Parse(raw string) (Target, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return Target{}, fmt.Errorf("%w: %s", errNotYouTube, httpx.HostOf(raw))
	}

	found, ok := linkTarget(parsed)
	if !ok {
		return Target{}, fmt.Errorf("%w: %s", errNotYouTube, httpx.HostOf(raw))
	}

	if !VideoID.MatchString(found.Video) {
		found.Video = ""
	}

	if !PlaylistID.MatchString(found.Playlist) {
		found.Playlist = ""
	}

	if found.Video == "" && found.Playlist == "" {
		return Target{}, fmt.Errorf("%w: %s", errNotYouTube, httpx.HostOf(raw))
	}

	return found, nil
}

// VideoPage returns the watch page of a video ref.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - string: the page URL.
//   - error: an error for a ref that is not a video ID.
func VideoPage(ref string) (string, error) {
	if !VideoID.MatchString(ref) {
		return "", fmt.Errorf("%w: %q", errBadRef, ref)
	}

	return Target{Video: ref, Playlist: "", music: false}.Page(), nil
}

// PlaylistPage returns the page of a playlist ref. That is the history page for [History], YouTube
// Music's for [LikedMusic], whose songs it keeps, and www.youtube.com's for the rest.
//
// Parameters:
//   - ref: the playlist, mix, or album ID, or [History].
//
// Returns:
//   - string: the page URL.
//   - error: an error for a ref that is not a playlist ID.
func PlaylistPage(ref string) (string, error) {
	if !PlaylistID.MatchString(ref) || VideoID.MatchString(ref) {
		return "", fmt.Errorf("%w: %q", errBadRef, ref)
	}

	if ref == History {
		return historyPage, nil
	}

	return Target{Video: "", Playlist: ref, music: ref == LikedMusic}.Page(), nil
}

// PlaylistSearchPage returns YouTube's search page for a query, with the filter that keeps its
// playlists alone.
//
// Parameters:
//   - query: the cleaned query.
//
// Returns:
//   - string: the page URL, with the query escaped.
func PlaylistSearchPage(query string) string {
	return searchPage + url.QueryEscape(query) + "&sp=" + url.QueryEscape(PlaylistFilter)
}

// CleanQuery readies a search query for yt-dlp by turning control characters into spaces, trimming
// space, and capping the length at 200 runes.
//
// Parameters:
//   - query: the words as the user typed them.
//
// Returns:
//   - string: the query, or "" when nothing is left.
func CleanQuery(query string) string {
	query = strings.TrimSpace(scrubControls(query))
	if runes := []rune(query); len(runes) > queryLimit {
		query = string(runes[:queryLimit])
	}

	return query
}

// Page returns the page yt-dlp reads a target from. For a YouTube Music link, that is the music
// host's, which gives music metadata, and www.youtube.com's otherwise.
//
// Returns:
//   - string: the page URL, built from the IDs alone.
func (t Target) Page() string {
	home := Home
	if t.music {
		home = musicHome
	}

	switch {
	case t.Video != "" && t.Playlist != "":
		return home + "/watch?v=" + t.Video + "&list=" + t.Playlist
	case t.Video != "":
		return home + "/watch?v=" + t.Video
	case strings.HasPrefix(t.Playlist, AlbumPrefix):
		return musicHome + "/browse/" + t.Playlist
	default:
		return home + "/playlist?list=" + t.Playlist
	}
}

// linkTarget reads what a link on one of YouTube's hosts names, before its IDs are checked.
//
// Parameters:
//   - parsed: the link.
//
// Returns:
//   - Target: the video and the playlist the link names.
//   - bool: whether the link is on one of YouTube's hosts.
func linkTarget(parsed *url.URL) (Target, bool) {
	host := strings.ToLower(parsed.Hostname())
	query := parsed.Query()
	found := Target{Video: "", Playlist: query.Get("list"), music: host == "music.youtube.com"}

	switch host {
	case "youtu.be":
		found.Video = strings.Trim(parsed.Path, "/")
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		found = pageTarget(parsed.Path, query.Get("v"), found)
	default:
		return Target{}, false
	}

	return found, true
}

// pageTarget reads the video or album that the path of a youtube.com page points to.
//
// Parameters:
//   - path: the page path, such as /watch or /shorts/dQw4w9WgXcQ.
//   - v: the page's v parameter.
//   - found: the target so far, with the page's playlist.
//
// Returns:
//   - Target: the target, with the video or album the path names.
func pageTarget(path, v string, found Target) Target {
	parts := strings.Split(strings.Trim(path, "/"), "/")

	switch {
	case parts[0] == "watch":
		found.Video = v
	case len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed"):
		found.Video = parts[1]
	case len(parts) == 2 && parts[0] == "browse" && strings.HasPrefix(parts[1], AlbumPrefix):
		found.Playlist = parts[1]
	default:
		// A playlist page gives only its list, which the target already has. Any other page gives
		// nothing that gofi plays.
	}

	return found
}

// scrubControls turns the control characters of a text, such as a newline in a query, into spaces.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text with a space for each of them.
func scrubControls(text string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}

		return r
	}, text)
}
