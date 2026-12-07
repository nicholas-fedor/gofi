// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TestFocused covers the row under the cursor of the column in focus: an album, then an artist,
// then a track. There is none past a column's end or in a column the view does not have.
func TestFocused(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, "Mezzanine", row.Album.Title)

	s.focus = paneArtists
	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindArtist, row.Kind)
	assert.Equal(t, "Massive Attack", row.Artist.Name)

	s.focus = paneTracks
	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Angel", row.Track.Title)

	s.trackList.Cursor = len(s.tracks)
	_, ok = s.Focused()
	assert.False(t, ok)

	s.focus = pane(9)
	_, ok = s.Focused()
	assert.False(t, ok)
}

// TestListing covers what the view tells its caller of its listing: the listed source, the
// column in focus, each column's cursor, and the rows that have loaded.
func TestListing(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	assert.Equal(t, "Local", s.source)
	assert.Equal(t, paneAlbums, s.focus)
	assert.Equal(t, library.ArtistsArtistRow, s.artists.Cursor())
	assert.Equal(t, library.ArtistsAlbumRow, s.albums.Cursor())
	assert.Equal(t, 0, s.trackList.Cursor)
	assert.Len(t, slices.Collect(s.artists.All()), library.ArtistsCount, "the background fill loaded every artist")
	assert.Len(t, slices.Collect(s.albums.All()), 5)
	assert.Equal(t, library.MezzanineTracks(), s.tracks)

	fresh, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())
	assert.Empty(t, fresh.source, "the view lists no source before it first opens")
}

// TestMarked covers the keys the view asks the favorites about: its artists, the picked artist's
// albums and the picked album's tracks, each by its kind's key.
func TestMarked(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	listed := slices.Collect(s.artists.All())
	albums := slices.Collect(s.albums.All())
	tracks := s.tracks

	keys := s.Marked(nil)
	require.Len(t, keys, len(listed)+len(albums)+len(tracks))

	// The loaded pages come in no particular order, so the artists' keys match as a set.
	artistKeys := make([]favorites.Key, 0, len(listed))
	for i := range listed {
		artistKeys = append(artistKeys, favorites.ArtistKey(&listed[i]))
	}

	assert.ElementsMatch(t, artistKeys, keys[:len(listed)])
	assert.Equal(t, favorites.AlbumKey(&albums[0]), keys[len(listed)])
	assert.Equal(t, favorites.TrackKey(tracks[0].Source, tracks[0].Ref), keys[len(listed)+len(albums)])
	assert.Nil(t, s.Art(layout.Rect{}), "the view shows no cover")
}

// TestArtistOrders covers the Artists view's orders on a source that lists its artists in each:
//   - the sort menu offers Name, Albums and Recently added, Name in use.
//   - choosing an order lists again from the top in it, with the Artists column in focus.
//   - choosing the order in use again runs it the other way.
//   - the Artists column's title carries an arrow while the artists list by name, and a click on
//     it sorts by name or turns that order around.
//   - a source that offers no order lists by name alone, with no menu and no title to click.
func TestArtistOrders(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	s, _ := newArtistsTest(t, boardRows, files)
	lineup, ok := s.rt.Lineup.(*fakeLineup)
	require.True(t, ok)

	lineup.list[0].ArtistSorts = catalog.ArtistSorts()
	settleArtists(t, s, openActive(s))

	// last returns the first query of the latest listing, which the background fill's queries follow.
	last := func() catalog.ArtistQuery {
		for i := len(files.ArtistQueries) - 1; i > 0; i-- {
			if files.ArtistQueries[i].Offset == 0 {
				return files.ArtistQueries[i]
			}
		}

		return files.ArtistQueries[0]
	}
	side := sorts{state: s}

	assert.Equal(t, []string{"Name", "Albums", "Recently added"}, side.Names())
	assert.Zero(t, side.Rule())
	assert.Zero(t, side.InUse())
	assert.Equal(t, title+style.GlyphAscending, s.artistsTitle())

	pressArtists(t, s, keymap.Right)
	settleArtists(t, s, side.Sort(1))
	assert.Equal(t, catalog.ArtistQuery{Offset: 0, Limit: last().Limit, Sort: catalog.ArtistAlbums}, last())
	assert.Equal(t, paneArtists, s.focus, "the listing starts again in the Artists column")
	assert.Equal(t, title, s.artistsTitle(), "no column names the album count order")

	settleArtists(t, s, side.Sort(1))
	assert.True(t, last().Reversed, "the order in use runs the other way")

	name, marked := designtest.ZoneAt(t, artistsCanvas(t, s, &playback.State{}), title+"      ")
	require.True(t, marked, "the Artists title takes clicks")

	cmd, took := s.Click(name)
	require.True(t, took)
	settleArtists(t, s, cmd)
	assert.Equal(t, catalog.ArtistName, last().Sort)
	assert.False(t, last().Reversed, "another order runs its own way first")

	cmd, _ = s.Click(nameZone{})
	settleArtists(t, s, cmd)
	assert.True(t, last().Reversed)
	assert.Equal(t, title+style.GlyphDescending, s.artistsTitle())

	plain, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())
	settleArtists(t, plain, openActive(plain))
	assert.Nil(t, sorts{state: plain}.Names(), "a source that offers no order has no menu")

	_, marked = designtest.ZoneAt(t, artistsCanvas(t, plain, &playback.State{}), title+style.GlyphAscending)
	assert.False(t, marked, "nor a title to click")
}
