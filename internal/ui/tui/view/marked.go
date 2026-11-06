// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"iter"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// AlbumKeys appends the favorites' keys of albums to keys, as [View.Marked] gathers them.
//
// Parameters:
//   - keys: the keys so far.
//   - albums: the albums.
//
// Returns:
//   - []favorites.Key: keys with the albums'.
func AlbumKeys(keys []favorites.Key, albums iter.Seq[media.Album]) []favorites.Key {
	for album := range albums {
		keys = append(keys, favorites.AlbumKey(&album))
	}

	return keys
}

// TrackKeys appends the favorites' keys of tracks to keys, as [View.Marked] gathers them.
//
// Parameters:
//   - keys: the keys so far.
//   - tracks: the tracks.
//
// Returns:
//   - []favorites.Key: keys with the tracks'.
func TrackKeys(keys []favorites.Key, tracks iter.Seq[media.Track]) []favorites.Key {
	for track := range tracks {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}
