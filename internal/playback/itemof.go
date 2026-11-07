// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import "github.com/nicholas-fedor/gofi/internal/catalog"

// ItemOf returns the queue item that plays a track. The item carries:
//   - the source key and the ref for the source registry to open.
//   - the album's ref that its cover art is fetched by.
//   - the ReplayGain data the player applies.
//   - the display metadata the player shows: the title, artist, album, format, year, track
//     number and length.
//
// A disc past the first says the album has several, so the item keeps it. Disc 1 and an unknown
// disc leave it at 0. The disc's track count needs the whole album, so it stays unknown. The
// queue keeps no genre, so the item leaves it out.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - Item: the item.
func ItemOf(track catalog.Track) Item {
	if track.Disc <= 1 {
		track.Disc = 0
	}

	track.Genre = ""

	return Item{Track: track, From: catalog.Origin{Source: "", Ref: ""}, TrackCount: 0}
}
