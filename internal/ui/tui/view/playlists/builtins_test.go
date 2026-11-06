// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// TestLoadBuiltin covers loading Favorites and Recently played for their details, one track per
// favorite or play, and a failure, which carries no rows.
func TestLoadBuiltin(t *testing.T) {
	t.Parallel()

	lister := ownLister()
	rows := designtest.OwnPlaylistRows()
	favs, recent := AlbumOf(&rows[0]), AlbumOf(&rows[1])

	msg, ok := loadBuiltin(t.Context(), 3, lister, &favs)().(tracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(3), msg.gen)
	assert.Equal(t, library.FavoritesRef, msg.ref)
	assert.Len(t, msg.favorites, len(lister.Favs))
	assert.Equal(t, lister.Favs[0].AsTrack(), msg.tracks[0])

	msg, ok = loadBuiltin(t.Context(), 3, lister, &recent)().(tracksMsg)
	require.True(t, ok)
	assert.Len(t, msg.plays.Plays, designtest.PlayCount)
	assert.Equal(t, library.PlayTrack(&lister.Plays.Plays[0]), msg.tracks[0])

	failing := mocks.NewMockBuiltins(t)
	failing.EXPECT().Recent(t.Context()).Return(library.Plays{}, errRefused).Once()

	msg, ok = loadBuiltin(t.Context(), 3, failing, &recent)().(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
	assert.Nil(t, msg.tracks)
	assert.Nil(t, msg.plays.Plays)
}

// TestBuiltinRows covers the rows of Favorites and Recently played:
//   - A favorite's icon, title, artist, source and length.
//   - An album's length in total minutes.
//   - The playing marker on the favorite track and the favorite station that play.
//   - Dim rows for favorites and plays that cannot play.
//   - When a play started.
//   - The playing marker on the newest play alone, while it is of what plays.
func TestBuiltinRows(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail
	numbers := favs.numbers()
	playing := playback.Item{
		Source: designtest.YouTubeKey, Ref: designtest.LikedTracks()[designtest.PlayingVideo].Ref, Title: "Dissolved Girl",
	}

	assert.Equal(t, []string{"◉", "In Rainbows", "Radiohead", "Local", "42:39"},
		builtinRow(favs, 1, numbers[1], &playing).Cells)
	assert.True(t, builtinRow(favs, 2, numbers[2], &playing).Playing)
	assert.True(t, builtinRow(favs, 5, numbers[5], &playing).Pending, "a favorite whose source is gone is dim")

	station := playback.Item{Source: source.RadioKey, Ref: "https://groove.example", Title: "SomaFM · Groove Salad"}
	assert.True(t, builtinRow(favs, 3, numbers[3], &station).Playing, "the station that plays is marked")
	assert.Equal(t, "Internet radio", builtinRow(favs, 3, numbers[3], &station).Cells[3])

	recent := builtinRig(t, 1).s.detail
	plays := recent.numbers()

	assert.Equal(t, []string{"♪", "Dissolved Girl", "Massive Attack", "YouTube", "2 min ago"},
		builtinRow(recent, 0, plays[0], &playing).Cells)
	assert.True(t, builtinRow(recent, 0, plays[0], &playing).Playing)
	assert.False(t, builtinRow(recent, 1, plays[1], &playing).Playing, "an older play is not the one that plays")
	assert.True(t, builtinRow(recent, 12, plays[12], &playing).Pending)
	assert.Equal(t, "source removed", builtinRow(recent, 12, plays[12], &playing).Cells[3])

	short := &openPlaylist{
		album: recent.album, list: detail.List{Tracks: recent.list.Tracks[:1]}, now: designtest.RecentNow,
	}
	assert.Empty(t, builtinRow(short, 0, "♪", &playing).Cells[4], "a row whose play has not loaded says nothing")
}

// TestBuiltinMeta covers the meta row of Favorites, which counts each kind it holds. The meta row
// of Recently played counts the plays. Either one's meta row is blank before it loads.
func TestBuiltinMeta(t *testing.T) {
	t.Parallel()

	favs, recent := builtinRig(t, 0).s.detail, builtinRig(t, 1).s.detail

	assert.Equal(t, "128 tracks  ·  12 albums  ·  5 artists  ·  3 stations", meta(favs))
	assert.Equal(t, "1,204 plays", meta(recent))

	one := *favs
	one.favorites = one.favorites[:1]
	assert.Equal(t, "1 track", builtinMeta(&one), "a kind it holds none of is left out")

	recent.list.Loaded = false
	assert.Empty(t, builtinMeta(recent))
}

// TestBuiltinEmptyCopy covers the one row of Favorites or Recently played while it holds
// nothing.
func TestBuiltinEmptyCopy(t *testing.T) {
	t.Parallel()

	rows := designtest.OwnPlaylistRows()

	assert.Equal(t, noFavoritesCopy, builtinEmptyCopy(newDetail(new(AlbumOf(&rows[0])), &view.Runtime{})))
	assert.Equal(t, noPlaysCopy, builtinEmptyCopy(newDetail(new(AlbumOf(&rows[1])), &view.Runtime{})))
}
