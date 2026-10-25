// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestMarks covers the predicates the views draw with: a key never answered is no favorite, and
// a key set as one marks its album, artist, track or queue entry, a queued stream as its station.
func TestMarks(t *testing.T) {
	t.Parallel()

	marks := New()

	album := media.Album{Source: sources.LocalKey, Ref: "al", Title: "Mezzanine"}
	artist := media.Artist{Source: sources.LocalKey, Ref: "Massive Attack", Name: "Massive Attack"}
	track := media.Track{Source: sources.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	stream := playback.Item{Source: sources.RadioKey, Ref: "https://groove.example/stream", Title: "Groove Salad"}

	assert.False(t, marks.Album(&album))
	assert.False(t, marks.Is(favorites.AlbumKey(&album)))

	marks.Set(favorites.AlbumKey(&album), true)
	marks.Set(favorites.ArtistKey(&artist), true)
	marks.Set(favorites.TrackKey(track.Source, track.Ref), true)
	marks.Set(Stream(stream.Ref), true)

	assert.True(t, marks.Album(&album))
	assert.True(t, marks.Artist(&artist))
	assert.True(t, marks.Track(&track))
	assert.True(t, marks.Queued(new(playback.ItemOf(track))))
	assert.True(t, marks.Queued(&stream))

	marks.Set(favorites.TrackKey(track.Source, track.Ref), false)
	assert.False(t, marks.Track(&track))

	assert.Equal(t, favorites.Key{
		Source: sources.RadioKey, Ref: "https://groove.example/stream", Kind: favorites.KindStation,
	}, Stream("https://groove.example/stream"))
}

// TestPlaying covers the player's mark: none while nothing is current or the current item is no
// favorite, and the favorite's mark once the current item was found to be one.
func TestPlaying(t *testing.T) {
	t.Parallel()

	marks := New()
	item := playback.Item{Source: sources.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	st := playback.State{Queue: []playback.Entry{{Item: item, ID: 1}}, Current: 1}

	assert.Empty(t, marks.Playing(&playback.State{}))
	assert.Empty(t, marks.Playing(&st))

	marks.playing = playing{source: item.Source, ref: item.Ref, gen: 0, asking: false, favorite: true}
	assert.True(t, marks.PlayingIs(&item))
	assert.Equal(t, style.GlyphFavorite, marks.Playing(&st))
}
