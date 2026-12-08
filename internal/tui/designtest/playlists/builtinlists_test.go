// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestBuiltinLists covers the boards of Favorites and Recently played. It checks the count of the
// favorites by kind and the plays, newest first. A station's play has the stream title that was on
// air. It also checks the rows that cannot play.
func TestBuiltinLists(t *testing.T) {
	t.Parallel()

	favs := BoardFavorites()
	require.Len(t, favs, 148)

	kinds := map[favorites.Kind]int{}
	for i := range favs {
		kinds[favs[i].Kind]++
	}

	assert.Equal(t, map[favorites.Kind]int{
		favorites.KindTrack: 128, favorites.KindAlbum: 12, favorites.KindArtist: 5, favorites.KindStation: 3,
	}, kinds)
	assert.Equal(t, availability.SourceGone, favs[5].Availability)

	plays := BoardPlays()
	require.Len(t, plays.Plays, PlayCount)
	require.Len(t, plays.Found, PlayCount)
	assert.True(t, plays.Plays[0].Started.After(plays.Plays[1].Started), "newest first")
	assert.Equal(t, source.RadioKey, plays.Plays[2].Source)
	assert.Equal(t, "Bonobo - Kerala", plays.Plays[2].StreamTitle)
	assert.Equal(t, availability.SourceGone, plays.Found[12])
	assert.True(t, RecentNow().After(plays.Plays[0].Started))
}
