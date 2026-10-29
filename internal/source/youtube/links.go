// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// target is what a YouTube link names: a video, a playlist, or a video in a playlist or mix.
type target struct {
	// video is the video ID, or "".
	video string
	// playlist is the playlist, mix or album ID, or "".
	playlist string
	// music reports whether the link is a YouTube Music one, whose pages give music metadata.
	music bool
}

// YouTube's addresses.
const (
	// Home is the address of YouTube, which a YouTube account records.
	Home = "https://www.youtube.com"
	// musicHome is the address of YouTube Music.
	musicHome = "https://music.youtube.com"
	// albumPrefix starts the browse ID of a YouTube Music album.
	albumPrefix = "MPRE"
	// queryLimit is the most runes of a search query gofi sends.
	queryLimit = 200
)

var (
	// ErrNotYouTube is returned for a link that is not a YouTube or YouTube Music link to a video
	// or playlist.
	ErrNotYouTube = errors.New("not a YouTube video or playlist link")
	// ErrBadRef is returned for a ref that is not a YouTube video or playlist ID.
	ErrBadRef = errors.New("not a YouTube video or playlist ID")
	// videoID is the form of a video ID.
	videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	// playlistID is the form of a playlist, mix or album ID.
	playlistID = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)
)

// IsLink reports whether a text is an http or https link, so a command can tell a link it
// passes on from a file path.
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

// parseLink reads what a YouTube link names. Only links on youtube.com, its www, m and music
// hosts, and youtu.be are taken, so yt-dlp is never asked to fetch any other site.
//
// Parameters:
//   - raw: the link, such as https://youtu.be/dQw4w9WgXcQ.
//
// Returns:
//   - target: the video, the playlist, or both.
//   - error: [ErrNotYouTube].
func parseLink(raw string) (target, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return target{}, fmt.Errorf("%w: %s", ErrNotYouTube, httpx.HostOf(raw))
	}

	found, ok := linkTarget(parsed)
	if !ok {
		return target{}, fmt.Errorf("%w: %s", ErrNotYouTube, httpx.HostOf(raw))
	}

	if !videoID.MatchString(found.video) {
		found.video = ""
	}

	if !playlistID.MatchString(found.playlist) {
		found.playlist = ""
	}

	if found.video == "" && found.playlist == "" {
		return target{}, fmt.Errorf("%w: %s", ErrNotYouTube, httpx.HostOf(raw))
	}

	return found, nil
}

// linkTarget reads what a link on one of YouTube's hosts names, before its IDs are checked.
//
// Parameters:
//   - parsed: the link.
//
// Returns:
//   - target: the video and the playlist the link names.
//   - bool: whether the link is on one of YouTube's hosts.
func linkTarget(parsed *url.URL) (target, bool) {
	host := strings.ToLower(parsed.Hostname())
	query := parsed.Query()
	found := target{video: "", playlist: query.Get("list"), music: host == "music.youtube.com"}

	switch host {
	case "youtu.be":
		found.video = strings.Trim(parsed.Path, "/")
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		found = pageTarget(parsed.Path, query.Get("v"), found)
	default:
		return target{}, false
	}

	return found, true
}

// pageTarget reads the video or album a youtube.com page path names.
//
// Parameters:
//   - path: the page path, such as /watch or /shorts/dQw4w9WgXcQ.
//   - v: the page's v parameter.
//   - found: the target so far, with the page's playlist.
//
// Returns:
//   - target: the target, with the video or album the path names.
func pageTarget(path, v string, found target) target {
	parts := strings.Split(strings.Trim(path, "/"), "/")

	switch {
	case parts[0] == "watch":
		found.video = v
	case len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed"):
		found.video = parts[1]
	case len(parts) == 2 && parts[0] == "browse" && strings.HasPrefix(parts[1], albumPrefix):
		found.playlist = parts[1]
	default:
		// A playlist page names only its list, and other pages name nothing gofi plays.
	}

	return found
}

// page returns the page yt-dlp reads a target from: the music host for a YouTube Music link,
// whose pages give music metadata, and www.youtube.com otherwise.
//
// Returns:
//   - string: the page URL, built from the IDs alone.
func (t target) page() string {
	home := Home
	if t.music {
		home = musicHome
	}

	switch {
	case t.video != "" && t.playlist != "":
		return home + "/watch?v=" + t.video + "&list=" + t.playlist
	case t.video != "":
		return home + "/watch?v=" + t.video
	case strings.HasPrefix(t.playlist, albumPrefix):
		return musicHome + "/browse/" + t.playlist
	default:
		return home + "/playlist?list=" + t.playlist
	}
}

// videoPage returns the watch page of a video ref.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - string: the page URL.
//   - error: [ErrBadRef] for a ref that is not a video ID.
func videoPage(ref string) (string, error) {
	if !videoID.MatchString(ref) {
		return "", fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	return target{video: ref, playlist: "", music: false}.page(), nil
}

// playlistPage returns the page of a playlist ref: the history page for [History], YouTube
// Music's for [LikedMusic], whose songs YouTube Music keeps, and www.youtube.com's for the rest.
//
// Parameters:
//   - ref: the playlist, mix or album ID, or [History].
//
// Returns:
//   - string: the page URL.
//   - error: [ErrBadRef] for a ref that is not a playlist ID.
func playlistPage(ref string) (string, error) {
	if !playlistID.MatchString(ref) || videoID.MatchString(ref) {
		return "", fmt.Errorf("%w: %q", ErrBadRef, ref)
	}

	if ref == History {
		return historyPage, nil
	}

	return target{video: "", playlist: ref, music: ref == LikedMusic}.page(), nil
}

// cleanQuery readies a search query for yt-dlp. It turns control characters into spaces and
// trims space. It caps the length at 200 runes.
//
// Parameters:
//   - query: the words as the user typed them.
//
// Returns:
//   - string: the query, or "" when nothing is left.
func cleanQuery(query string) string {
	query = strings.TrimSpace(scrubControls(query))
	if runes := []rune(query); len(runes) > queryLimit {
		query = string(runes[:queryLimit])
	}

	return query
}

// scrubControls turns the control characters of a text, such as a newline in a query, into
// spaces.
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
