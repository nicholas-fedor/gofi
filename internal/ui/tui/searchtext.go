// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// counts describes the results for the panel title, such as "43 results · 2 of 3 sources".
// A source counts as finished once it answered, timed out or failed.
//
// Returns:
//   - string: the description, or "" when there is no query.
func (s *searchState) counts() string {
	if len(s.groups) == 0 {
		return ""
	}

	found, finished, asked := 0, 0, 0

	for i := range s.groups {
		group := &s.groups[i]

		switch group.status {
		case searchOut:
			continue
		case searchDone:
			found += resultCount(&group.results)
		case searchSearching, searchTimedOut, searchFailed:
			// Only answers hold matches.
		default:
			// No other statuses exist.
		}

		asked++

		if group.status != searchSearching {
			finished++
		}
	}

	return fmt.Sprintf("%s · %d of %d %s", plural(found, "result"), finished, asked, noun(asked, "source"))
}

// nothingFound reports whether the search has finished and found nothing: every source it asked
// has finished, at least one of them answered, and no answer holds a match.
//
// Returns:
//   - bool: whether the results are empty for good.
func (s *searchState) nothingFound() bool {
	answered := false

	for i := range s.groups {
		group := &s.groups[i]

		switch group.status {
		case searchSearching:
			return false
		case searchDone:
			if resultCount(&group.results) > 0 {
				return false
			}

			answered = true
		case searchOut, searchTimedOut, searchFailed:
			// No answer, and nothing more to wait for.
		default:
			// No other statuses exist.
		}
	}

	return answered
}

// noun returns word, with an s when n is not 1.
//
// Parameters:
//   - n: how many there are.
//   - word: the singular word.
//
// Returns:
//   - string: the word for n.
func noun(n int, word string) string {
	if n == 1 {
		return word
	}

	return word + "s"
}

// plural returns n and the word for it, such as "1 result" or "1,284 results".
//
// Parameters:
//   - n: how many there are.
//   - word: the singular word.
//
// Returns:
//   - string: the count and the word.
func plural(n int, word string) string {
	return thousands(n) + " " + noun(n, word)
}

// resultCount returns how many matches results hold.
//
// Parameters:
//   - results: the matches.
//
// Returns:
//   - int: the number of artists, albums, tracks and playlists together.
func resultCount(results *sources.Results) int {
	return len(results.Artists) + len(results.Albums) + len(results.Tracks) + len(results.Playlists)
}

// trackDetail returns the details a track's row shows after its title: its album, or the user
// who posted it for a source whose users post its tracks, such as a YouTube channel or a
// SoundCloud uploader, which the track holds as its artist.
//
// Parameters:
//   - group: the group the track belongs to.
//   - track: the track.
//
// Returns:
//   - string: the album or the channel, or "" when unknown.
func trackDetail(group *searchGroup, track *sources.Track) string {
	if postedSource(group.source.Key) {
		return track.Artist
	}

	return track.Album
}

// albumCount describes how many albums an artist has, such as "6 albums".
//
// Parameters:
//   - albums: the number of albums, or 0 when unknown.
//
// Returns:
//   - string: the description, or "" when the number is unknown.
func albumCount(albums int) string {
	if albums <= 0 {
		return ""
	}

	return plural(albums, "album")
}

// joinDetails joins the details that are known with " · ".
//
// Parameters:
//   - details: the details, each "" when unknown.
//
// Returns:
//   - string: the known details joined.
func joinDetails(details ...string) string {
	known := make([]string, 0, len(details))

	for _, detail := range details {
		if detail != "" {
			known = append(known, detail)
		}
	}

	return strings.Join(known, separator)
}

// tookText formats how long a source took to answer, such as "18 ms" or "1.2 s".
//
// Parameters:
//   - took: the time the source took.
//
// Returns:
//   - string: the formatted time.
func tookText(took time.Duration) string {
	if took < time.Second {
		return strconv.FormatInt(took.Milliseconds(), 10) + " ms"
	}

	return fmt.Sprintf("%.1f s", took.Seconds())
}

// trackLength formats a track's length, or nothing when it is unknown.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the formatted length, such as "2:31", or "".
func trackLength(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return clock(length)
}
