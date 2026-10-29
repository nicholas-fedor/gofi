// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// counts describes the results for the panel title, such as "43 results · 2 of 3 sources".
// A source counts as finished once it answered, timed out or failed.
//
// Returns:
//   - string: the description, or "" when there is no query.
func (s *State) counts() string {
	if len(s.groups) == 0 {
		return ""
	}

	found, finished, asked := 0, 0, 0

	for i := range s.groups {
		group := &s.groups[i]

		switch group.status {
		case statusOut:
			continue
		case statusDone:
			found += resultCount(&group.results)
		case statusSearching, statusTimedOut, statusFailed:
			// Only answers hold matches.
		default:
			// No other statuses exist.
		}

		asked++

		if group.status != statusSearching {
			finished++
		}
	}

	return fmt.Sprintf("%s · %d of %d %s",
		format.Plural(found, "result"), finished, asked, format.Noun(asked, "source"))
}

// nothingFound reports whether the search has finished and found nothing. Every source it asked
// has finished and at least one of them answered. No answer holds a match.
//
// Returns:
//   - bool: whether the results are empty for good.
func (s *State) nothingFound() bool {
	answered := false

	for i := range s.groups {
		group := &s.groups[i]

		switch group.status {
		case statusSearching:
			return false
		case statusDone:
			if resultCount(&group.results) > 0 {
				return false
			}

			answered = true
		case statusOut, statusTimedOut, statusFailed:
			// No answer, and nothing more to wait for.
		default:
			// No other statuses exist.
		}
	}

	return answered
}

// resultCount returns how many matches results hold.
//
// Parameters:
//   - results: the matches.
//
// Returns:
//   - int: the number of artists, albums, tracks and playlists together.
func resultCount(results *media.Results) int {
	return len(results.Artists) + len(results.Albums) + len(results.Tracks) + len(results.Playlists)
}

// trackDetail returns the details a track's row shows after its title: its album, or the user who
// posted it. The user shows for a source whose users post its tracks, such as a YouTube channel
// or a SoundCloud uploader. The track holds that user as its artist.
//
// Parameters:
//   - group: the group the track belongs to.
//   - track: the track.
//
// Returns:
//   - string: the album or the channel, or "" when unknown.
func trackDetail(group *sourceGroup, track *media.Track) string {
	if accounts.UserPosted(group.source.Key) {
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

	return format.Plural(albums, "album")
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
