// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"iter"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Marks tells which of the rows a view shows are favorites, as far as the TUI has asked.
type Marks interface {
	// Album reports whether an album is a favorite.
	Album(album *catalog.Album) bool
	// Artist reports whether an artist is a favorite.
	Artist(artist *catalog.Artist) bool
	// Track reports whether a track is a favorite.
	Track(track *catalog.Track) bool
	// Queued reports whether a queue entry's item is a favorite.
	Queued(item *queue.Item) bool
}

// UnfavorMsg asks the TUI to unmark a favorite at once, as x does on a row of Favorites. The
// favorite's mark follows, and a toast says what changed.
type UnfavorMsg struct {
	// Favorite is the favorite.
	Favorite favorites.Favorite
}

// AlbumKeys appends the favorites' keys of albums to keys, as [View.Marked] gathers them.
//
// Parameters:
//   - keys: the keys so far.
//   - albums: the albums.
//
// Returns:
//   - []favorites.Key: keys with the albums'.
func AlbumKeys(keys []favorites.Key, albums iter.Seq[catalog.Album]) []favorites.Key {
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
func TrackKeys(keys []favorites.Key, tracks iter.Seq[catalog.Track]) []favorites.Key {
	for track := range tracks {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}
