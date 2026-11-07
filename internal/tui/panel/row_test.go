// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestRowOf covers a row of a kind, which holds no value yet.
func TestRowOf(t *testing.T) {
	t.Parallel()

	row := RowOf(favorites.KindAlbum)

	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Nil(t, row.Item)
	assert.Nil(t, row.Station)
	assert.Empty(t, row.Album.Title)
}

// TestItemRow covers the row of a queue item: a station's for a radio stream, and a track's for any
// other. The row holds a copy of the item.
func TestItemRow(t *testing.T) {
	t.Parallel()

	track := queue.Item{Source: source.LocalKey, Ref: "/music/angel.flac", Title: "Angel"}
	stream := queue.Item{Source: source.RadioKey, Ref: "https://radio", Title: "Groove Salad"}

	row := ItemRow(&track)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	require.NotNil(t, row.Item)
	assert.Equal(t, "Angel", row.Item.Title)

	track.Title = "changed"
	assert.Equal(t, "Angel", row.Item.Title, "the row keeps its own copy")

	assert.Equal(t, favorites.KindStation, ItemRow(&stream).Kind)
}
