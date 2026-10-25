// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import "github.com/nicholas-fedor/gofi/internal/media"

// ItemOf returns the queue item that plays a track. It carries the source key and the ref for
// the source registry to open, the album's ref that its cover art is fetched by, the ReplayGain
// data the player applies, and the display metadata the player shows: the title, artist, album,
// format, year, track number and length. A disc past the first says the album has several, so
// the item keeps it, while disc 1 and an unknown disc leave it at 0. The disc's track count needs
// the whole album, so it stays unknown.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - Item: the item.
func ItemOf(track media.Track) Item {
	disc := 0
	if track.Disc > 1 {
		disc = track.Disc
	}

	return Item{
		Source:     track.Source,
		Ref:        track.Ref,
		Title:      track.Title,
		Artist:     track.Artist,
		Album:      track.Album,
		AlbumRef:   track.AlbumRef,
		From:       media.Origin{Source: "", Ref: ""},
		Format:     track.Format,
		Gain:       track.Gain,
		Year:       track.Year,
		Disc:       disc,
		Number:     track.Number,
		TrackCount: 0,
		Duration:   track.Duration,
	}
}
