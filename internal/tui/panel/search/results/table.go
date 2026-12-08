// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// lengthCells is the cells a track's length takes at most in the search results, as in
// 58:21, which the label of a track that does not play in full keeps clear of.
const lengthCells = 5

// Counts describes the results for the panel title, such as "43 results · 2 of 3 sources".
//
// A source counts as finished once it answered, timed out or failed.
//
// Returns:
//   - string: the description, or "" when there is no query.
func (l *List) Counts() string {
	if len(l.groups) == 0 {
		return ""
	}

	found, finished, asked := 0, 0, 0

	for i := range l.groups {
		group := &l.groups[i]

		switch group.status {
		case statusOut:
			continue
		case statusDone:
			found += resultCount(&group.Results)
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

// nothingFound reports whether the search has finished and found nothing.
//
// Every source in the search has finished and at least one of them answered. Every answer is
// empty.
//
// Returns:
//   - bool: whether the results are empty and no answer is still to come.
func (l *List) nothingFound() bool {
	answered := false

	for i := range l.groups {
		group := &l.groups[i]

		switch group.status {
		case statusSearching:
			return false
		case statusDone:
			if resultCount(&group.Results) > 0 {
				return false
			}

			answered = true
		case statusOut, statusTimedOut, statusFailed:
			// The source gave no answer and will give none.
		default:
			// No other statuses exist.
		}
	}

	return answered
}

// drawItem draws one match: its name or title, its details and, for a track, its length. A
// playlist's details are its owner and its track or video count. A track that does not play in
// full is dim throughout. A video its source found cannot play reads unavailable in place of its
// length. Another source's track, such as SoundCloud's, keeps its length and says why it does not
// play: preview only or unavailable. That label is right-aligned a space left of the length's
// column.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the canvas row.
//   - cols: the columns of the results.
//   - list: the results the match belongs to.
//   - line: the match's line.
//   - styles: the styles of the row.
func drawItem(cv *canvas.Canvas, row int, cols *columns, list *List, line *resultLine,
	styles *itemStyles,
) {
	results := &list.groups[line.group].Results

	var title, detail, length, label string

	detailStyle := styles.muted

	switch line.kind {
	case kindArtist:
		artist := &results.Artists[line.index]

		title, detail, detailStyle = artist.Name, albumCount(artist.Albums), styles.dim
	case kindAlbum:
		album := &results.Albums[line.index]

		title, detail = album.Title, format.Join(album.Artist, format.Year(album.Year))
	case kindTrack:
		track := &results.Tracks[line.index]

		title, detail = track.Title, trackDetail(&list.groups[line.group], track, list.kinds)

		var held bool

		length, label, held = heldBackText(track, list.avail(track), list.kinds)
		if held {
			styles = &itemStyles{primary: styles.dim, muted: styles.dim, dim: styles.dim, mark: styles.mark}
			detailStyle = styles.dim
		}
	case kindPlaylist:
		playlist := &results.Playlists[line.index]

		count := caption.PlaylistCount(playlist.Source, playlist.Count, list.kinds)

		title, detail = playlist.Title, format.Join(playlist.Owner, count)
	default:
		return
	}

	labelEnd, detailWidth := cols.end-max(canvas.Width(length), lengthCells)-1, cols.secondWidth
	if label != "" {
		detailWidth = min(detailWidth, max(labelEnd-canvas.Width(label)-1-cols.second, 0))
	}

	cv.Text(cols.first, row, canvas.Fit(title, cols.firstWidth), styles.primary, -1)
	cv.Text(cols.second, row, canvas.Fit(detail, detailWidth), detailStyle, -1)
	cv.Text(labelEnd-canvas.Width(label), row, label, styles.dim, -1)
	cv.Text(cols.end-canvas.Width(length), row, length, styles.dim, -1)
}

// heldBackText returns what a search's track row shows at its right: its length, and for a track
// that does not play in full, why. A video its source found cannot play reads unavailable in
// place of its length. Another source's track keeps its length beside why.
//
// Parameters:
//   - track: the track.
//   - access: how much of the track its source lets gofi play.
//   - kinds: declares which kinds of source play videos, or nil.
//
// Returns:
//   - length: the length, or unavailable.
//   - label: why the track does not play in full, or "".
//   - held: whether the track does not play in full, which dims its row.
//
//nolint:nonamedreturns // Same-type returns need names.
func heldBackText(
	track *catalog.Track, access catalog.Availability, kinds accounts.Declarer,
) (length, label string, held bool) {
	length = format.Length(track.Duration)

	switch {
	case access == catalog.Available:
		return length, "", false
	case accounts.DeclarationOf(track.Source, kinds).PlaysVideos:
		return table.Unavailable, "", true
	default:
		return length, access.String(), true
	}
}

// resultCount returns how many matches results hold.
//
// Parameters:
//   - results: the matches.
//
// Returns:
//   - int: the number of artists, albums, tracks and playlists together.
func resultCount(results *catalog.Results) int {
	return len(results.Artists) + len(results.Albums) + len(results.Tracks) + len(results.Playlists)
}

// trackDetail returns the details a track's row shows after its title: its album, or the user who
// posted it. The user shows for a source whose kind declares its users post its tracks, such as a
// YouTube channel or a SoundCloud uploader. The track holds that user as its artist.
//
// Parameters:
//   - group: the group the track belongs to.
//   - track: the track.
//   - kinds: declares which kinds of source hold tracks their users post, or nil.
//
// Returns:
//   - string: the album or the channel, or "" when unknown.
func trackDetail(group *Group, track *catalog.Track, kinds accounts.Declarer) string {
	if accounts.DeclarationOf(group.Source.Key, kinds).UserPosted {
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
