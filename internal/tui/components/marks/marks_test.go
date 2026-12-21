// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TestMarks covers the predicates the views draw with:
//   - a key never answered is no favorite.
//   - a key set as one marks its album, artist, track, or queue entry.
//   - a queued stream is marked as its station.
func TestMarks(t *testing.T) {
	t.Parallel()

	marks := New()

	album := catalog.Album{Source: source.LocalKey, Ref: "al", Title: "Mezzanine"}
	artist := catalog.Artist{Source: source.LocalKey, Ref: "Massive Attack", Name: "Massive Attack"}
	track := catalog.Track{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	stream := queue.Item{Source: source.RadioKey, Ref: "https://groove.example/stream", Title: "Groove Salad"}

	assert.False(t, marks.Album(&album))
	assert.False(t, marks.is(favorites.AlbumKey(&album)))

	marks.set(favorites.AlbumKey(&album), true)
	marks.set(favorites.ArtistKey(&artist), true)
	marks.set(favorites.TrackKey(track.Source, track.Ref), true)
	marks.set(favorites.StreamKey(stream.Ref), true)

	assert.True(t, marks.Album(&album))
	assert.True(t, marks.Artist(&artist))
	assert.True(t, marks.Track(&track))
	assert.True(t, marks.Queued(new(queue.ItemOf(track))))
	assert.True(t, marks.Queued(&stream))

	marks.set(favorites.TrackKey(track.Source, track.Ref), false)
	assert.False(t, marks.Track(&track))
}

// TestPlaying covers the player's mark. The player has none while nothing is current or the current
// item is no favorite. The favorite's mark shows once the current item was found to be one.
func TestPlaying(t *testing.T) {
	t.Parallel()

	marks := New()
	item := queue.Item{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	st := playback.State{Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1}

	assert.Empty(t, marks.Playing(&playback.State{}))
	assert.Empty(t, marks.Playing(&st))

	marks.playing = playing{source: item.Source, ref: item.Ref, gen: 0, asking: false, favorite: true}
	assert.True(t, marks.playingIs(&item))
	assert.Equal(t, style.GlyphFavorite, marks.Playing(&st))
}
