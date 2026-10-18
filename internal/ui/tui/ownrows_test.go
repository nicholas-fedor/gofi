// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// TestBuiltinRows covers the rows of Favorites and Recently played: a favorite's icon, title,
// artist, source and length, an album's in total minutes, the playing marker on the favorite
// track and the favorite station that play, dim rows for favorites and plays that cannot play,
// and when a play started, the playing marker on the newest play alone while it is of what plays.
func TestBuiltinRows(t *testing.T) {
	t.Parallel()

	favs := boardFavoritesDetail(t)
	numbers := favs.numbers()
	playing := playback.Item{Source: boardYouTubeKey, Ref: likedVideos()[boardPlayingVideo].Ref, Title: "Dissolved Girl"}

	assert.Equal(t, []string{"◉", "In Rainbows", "Radiohead", localName, "42:39"},
		builtinRow(favs, 1, numbers[1], &playing).Cells)
	assert.True(t, builtinRow(favs, 2, numbers[2], &playing).Playing)
	assert.True(t, builtinRow(favs, 5, numbers[5], &playing).Pending, "a favorite whose source is gone is dim")

	station := playback.Item{Source: sources.RadioKey, Ref: "https://groove.example", Title: "SomaFM · Groove Salad"}
	assert.True(t, builtinRow(favs, 3, numbers[3], &station).Playing, "the station that plays is marked")
	assert.Equal(t, "Internet radio", builtinRow(favs, 3, numbers[3], &station).Cells[3])

	recent := boardRecentDetail(t)
	plays := recent.numbers()

	assert.Equal(t, []string{"♪", "Dissolved Girl", "Massive Attack", "YouTube", "2 min ago"},
		builtinRow(recent, 0, plays[0], &playing).Cells)
	assert.True(t, builtinRow(recent, 0, plays[0], &playing).Playing)
	assert.False(t, builtinRow(recent, 1, plays[1], &playing).Playing, "an older play is not the one that plays")
	assert.True(t, builtinRow(recent, 12, plays[12], &playing).Pending)
	assert.Equal(t, "source removed", builtinRow(recent, 12, plays[12], &playing).Cells[3])

	short := &playlistDetail{album: recent.album, list: albumdetail.List{Tracks: recent.list.Tracks[:1]}, now: recentNow}
	assert.Empty(t, builtinRow(short, 0, "♪", &playing).Cells[4], "a row whose play has not loaded says nothing")
}

// TestFavoriteCells covers what a favorite shows and when it plays: a track's length and an
// album's, nothing for an artist or a station, and which kinds the current item plays.
func TestFavoriteCells(t *testing.T) {
	t.Parallel()

	track := favorites.Favorite{Source: sources.LocalKey, Ref: "/a.flac", Kind: favorites.KindTrack, Duration: designtest.MinSec(4, 50)}
	album := favorites.Favorite{Source: sources.LocalKey, Ref: "al", Kind: favorites.KindAlbum, Duration: designtest.MinSec(74, 26)}
	artist := favorites.Favorite{Source: sources.LocalKey, Ref: "Air", Kind: favorites.KindArtist}

	assert.Equal(t, "4:50", favoriteLength(&track))
	assert.Equal(t, "74:26", favoriteLength(&album))
	assert.Empty(t, favoriteLength(&artist))

	assert.True(t, favoritePlays(&track, &playback.Item{Source: sources.LocalKey, Ref: "/a.flac"}))
	assert.False(t, favoritePlays(&album, &playback.Item{Source: sources.LocalKey, Ref: "al"}))
	assert.False(t, favoritePlays(&favorites.Favorite{Kind: favorites.Kind(9)}, &playback.Item{}))

	assert.Equal(t, []string{"◉", "♫", "◎", "♪", "♪"}, []string{
		kindIcon(favorites.KindAlbum), kindIcon(favorites.KindArtist), kindIcon(favorites.KindStation),
		kindIcon(favorites.KindTrack), kindIcon(favorites.Kind(9)),
	})
	assert.Equal(t, []string{"◎", "♪"}, []string{playIcon(sources.RadioKey), playIcon(sources.LocalKey)})
	assert.Empty(t, originName(playlists.Availability(9), sources.LocalKey, nil))
}

// TestBuiltinMeta covers the meta row of Favorites, which counts each kind it holds, of Recently
// played, which counts the plays, and of either before it loads, which is blank.
func TestBuiltinMeta(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "128 tracks  ·  12 albums  ·  5 artists  ·  3 stations", playlistMeta(boardFavoritesDetail(t)))
	assert.Equal(t, "1,204 plays", playlistMeta(boardRecentDetail(t)))

	waiting := boardRecentDetail(t)
	waiting.list.Loaded = false
	assert.Empty(t, builtinMeta(waiting))

	one := boardFavoritesDetail(t)
	one.favorites = one.favorites[:1]
	assert.Equal(t, "1 track", builtinMeta(one), "a kind it holds none of is left out")
}
