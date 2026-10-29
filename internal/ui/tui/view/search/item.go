// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// lengthCells is the cells a track's length takes at most in the search results, as in
// 58:21, which the label of a track that does not play in full keeps clear of.
const lengthCells = 5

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
//   - state: the search the match belongs to.
//   - line: the match's line.
//   - styles: the styles of the row.
func drawItem(cv *canvas.Canvas, row int, cols *columns, state *State, line *resultLine,
	styles *itemStyles,
) {
	results := &state.groups[line.group].results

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

		title, detail = track.Title, trackDetail(&state.groups[line.group], track)

		var held bool

		length, label, held = heldBackText(track, state.availability(track))
		if held {
			styles = &itemStyles{primary: styles.dim, muted: styles.dim, dim: styles.dim, mark: styles.mark}
			detailStyle = styles.dim
		}
	case kindPlaylist:
		playlist := &results.Playlists[line.index]

		count := caption.PlaylistCount(playlist.Source, playlist.Count)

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
//
// Returns:
//   - length: the length, or unavailable.
//   - label: why the track does not play in full, or "".
//   - held: whether the track does not play in full, which dims its row.
//
//nolint:nonamedreturns // Same-type returns need names.
func heldBackText(track *media.Track, access media.Availability) (length, label string, held bool) {
	length = format.Length(track.Duration)

	switch {
	case access == media.Available:
		return length, "", false
	case accounts.PlaysVideos(track.Source):
		return table.Unavailable, "", true
	default:
		return length, access.String(), true
	}
}
