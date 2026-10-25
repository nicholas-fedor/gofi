// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Marks is which of the rows the views show are favorites, as the favorites answered for them,
// and whether the current item is one, so the views and the player mark them.
//
// It holds no lock, so only the update loop may use it.
type Marks struct {
	// known holds the answered keys: true for a favorite, false for a row that is not one.
	known map[favorites.Key]bool
	// asked holds the keys asked about in the current generation, answered or not.
	asked map[favorites.Key]bool
	// playing is what the current item was last found to be.
	playing playing
	// gen counts the changes to the favorites, so an answer asked for before one is dropped.
	gen uint64
}

// playing is whether the current item is a favorite.
type playing struct {
	// source is the key of the source of the item asked about.
	source string
	// ref is the Ref of the item asked about.
	ref string
	// gen is the generation of the marks the question was asked in.
	gen uint64
	// asking reports whether the question is in flight.
	asking bool
	// favorite reports whether the item is a favorite, as last answered.
	favorite bool
}

// New returns the marks with nothing answered yet.
//
// Returns:
//   - Marks: the marks.
func New() Marks {
	return Marks{
		known: nil, asked: nil, playing: playing{source: "", ref: "", gen: 0, asking: false, favorite: false}, gen: 0,
	}
}

// Stream returns the key the marks keep the answer for a queued radio stream under: its stream
// address in a station's place, which no station's ID takes, since an ID is digits alone.
//
// Parameters:
//   - rawURL: the stream address, as the queue item holds it.
//
// Returns:
//   - favorites.Key: the key.
func Stream(rawURL string) favorites.Key {
	return favorites.Key{Source: sources.RadioKey, Ref: rawURL, Kind: favorites.KindStation}
}

// Album reports whether an album is a favorite, as last answered.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (m *Marks) Album(album *media.Album) bool {
	return m.Is(favorites.AlbumKey(album))
}

// Artist reports whether an artist is a favorite, as last answered.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - bool: whether it is.
func (m *Marks) Artist(artist *media.Artist) bool {
	return m.Is(favorites.ArtistKey(artist))
}

// Changed starts a new generation after the favorites changed: every key is asked about again,
// and the current item too, while the answers so far keep showing.
func (m *Marks) Changed() {
	m.gen++

	m.asked = nil
	m.playing.asking = false
}

// Is reports whether a key is a favorite, as last answered.
//
// Parameters:
//   - key: the key.
//
// Returns:
//   - bool: whether it is, false while it was never answered.
func (m *Marks) Is(key favorites.Key) bool {
	return m.known[key]
}

// Playing returns the mark that follows the player's title: the favorite's mark while the
// current item of a playback state is a favorite.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - string: [style.GlyphFavorite], or "" while nothing is current or the current item is no
//     favorite.
func (m *Marks) Playing(st *playback.State) string {
	if item, ok := st.CurrentItem(); ok && m.PlayingIs(&item) {
		return style.GlyphFavorite
	}

	return ""
}

// PlayingIs reports whether an item is the current item and a favorite, which marks the player.
//
// Parameters:
//   - item: the current item.
//
// Returns:
//   - bool: whether the item was last found to be a favorite.
func (m *Marks) PlayingIs(item *playback.Item) bool {
	return m.playing.favorite && m.playing.source == item.Source && m.playing.ref == item.Ref
}

// Queued reports whether a queue entry is a favorite, as last answered: a radio stream as its
// station, and anything else as a track.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether it is.
func (m *Marks) Queued(item *playback.Item) bool {
	if item.Source == sources.RadioKey {
		return m.Is(Stream(item.Ref))
	}

	return m.Is(favorites.TrackKey(item.Source, item.Ref))
}

// Set records what a key now is, as a change the TUI made says, ahead of the answers that follow
// the change.
//
// Parameters:
//   - key: the key.
//   - favorite: whether it is a favorite now.
func (m *Marks) Set(key favorites.Key, favorite bool) {
	if m.known == nil {
		m.known = map[favorites.Key]bool{}
	}

	m.known[key] = favorite
}

// Track reports whether a track is a favorite, as last answered.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (m *Marks) Track(track *media.Track) bool {
	return m.Is(favorites.TrackKey(track.Source, track.Ref))
}
