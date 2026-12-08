// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestArtistsAsk covers what asks a source for rows:
//   - the pagers of the artists and of an artist's albums, each asking for the page it is given
//     in its order.
//   - the command asking for the picked album's tracks with the pick it was asked for.
//
// Each failure is wrapped to say what failed.
func TestArtistsAsk(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	artists, err := artistPager(files, catalog.ArtistName, false)(t.Context(), catalog.DefaultPageSize, catalog.DefaultPageSize)
	require.NoError(t, err)
	assert.Equal(t, "Artist 100", artists.Items[0].Name)
	assert.Equal(t, catalog.ArtistQuery{Offset: catalog.DefaultPageSize, Limit: catalog.DefaultPageSize},
		files.ArtistQueries[len(files.ArtistQueries)-1])
	assert.Nil(t, artistPager(nil, catalog.ArtistName, false), "a source that cannot list its artists has no pager")

	albums, err := view.AlbumPager(files, catalog.AlbumQuery{Artist: "artist-14", Sort: catalog.SortYear})(t.Context(), 0, catalog.DefaultPageSize)
	require.NoError(t, err)
	assert.Len(t, albums.Items, 5)
	assert.Equal(t, catalog.AlbumQuery{Artist: "artist-14", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortYear},
		files.AlbumQueries[len(files.AlbumQueries)-1])

	tracks, ok := s.askTracks()().(tracksMsg)
	require.True(t, ok)
	assert.Len(t, tracks.tracks, 11)
	assert.Equal(t, s.album.seq, tracks.seq)

	files.Err = errWindowLoad

	_, err = artistPager(files, catalog.ArtistName, false)(t.Context(), 0, catalog.DefaultPageSize)
	require.ErrorIs(t, err, errWindowLoad)
	require.ErrorContains(t, err, "load artists")

	_, err = view.AlbumPager(files, catalog.AlbumQuery{Artist: "artist-14", Sort: catalog.SortYear})(t.Context(), 0, catalog.DefaultPageSize)
	require.ErrorContains(t, err, "load albums")

	tracks, _ = s.askTracks()().(tracksMsg)
	assert.ErrorContains(t, tracks.err, "load tracks")
}

// TestArtistsAlbumOrder covers the Albums column asking for an artist's albums in the order the
// sort menu keeps for one artist's albums when the artist is picked: year by default, and an
// order chosen in its place for the next pick.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	lastSort := func() catalog.AlbumSort { return files.AlbumQueries[len(files.AlbumQueries)-1].Sort }

	assert.Equal(t, catalog.SortYear, lastSort())

	s.albumOrder = func() catalog.AlbumSort { return catalog.SortName }

	pressArtists(t, s, "left", "j")
	assert.Equal(t, catalog.SortName, lastSort(), "the next pick asks in the order chosen")
}

// TestArtistsAskCanceled covers the requests for a pick running under the pick's context. A new
// pick cancels the requests of the one before it.
func TestArtistsAskCanceled(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	ask := s.askTracks()

	s.album.drop()

	tracks, ok := ask().(tracksMsg)
	require.True(t, ok)
	assert.ErrorIs(t, tracks.err, context.Canceled)
}

// settleArtists runs a command and every command that the delivered messages start, until no
// command is left. It gives the Artists view its own messages. It unpacks batches, as the program
// would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as a TracksMsg, in order.
func settleArtists(t *testing.T, s *State, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	queue := []tea.Cmd{cmd}

	var others []tea.Msg

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			follow, ok := s.Update(msg)
			if !ok {
				others = append(others, msg)
			}

			queue = append(queue, follow)
		}
	}

	return others
}

// TestArtistsStaleAnswers covers answers from an older generation, another source or an
// earlier pick being dropped. The listing is unchanged and reports no failure.
func TestArtistsStaleAnswers(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	_, gen := lineupOf(s).Generation()
	page := catalog.Page[catalog.Album]{Items: []catalog.Album{{Title: "Stale"}}, Total: 1}

	// tests lists answers that must change nothing.
	tests := []struct {
		name string
		msg  tea.Msg
	}{
		{name: "older generation", msg: pageMsg{PageMsg: list.PageMsg[catalog.Artist]{Err: errWindowLoad, Key: source.LocalKey, Page: catalog.Page[catalog.Artist]{}, Index: 0, Gen: gen - 1}}},
		{name: "other source", msg: pageMsg{PageMsg: list.PageMsg[catalog.Artist]{Err: errWindowLoad, Key: "server:1", Page: catalog.Page[catalog.Artist]{}, Index: 0, Gen: gen}}},
		{name: "earlier artist pick", msg: albumsMsg{PageMsg: list.PageMsg[catalog.Album]{
			Err: nil, Key: pickKey(source.LocalKey, s.artist.seq-1), Page: page, Index: 0, Gen: gen,
		}}},
		{name: "earlier album pick", msg: tracksMsg{
			err: errWindowLoad, key: source.LocalKey, tracks: nil, gen: gen, seq: s.album.seq - 1,
		}},
	}

	for _, tt := range tests {
		cmd, ok := s.Update(tt.msg)
		assert.True(t, ok, tt.name)
		assert.Nil(t, cmd, tt.name)
	}

	assert.NoError(t, s.artists.Err())
	assert.NoError(t, s.tracksErr)

	album, _ := s.albums.Row(0)
	assert.Equal(t, "Blue Lines", album.Title)

	_, ok := s.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	assert.False(t, ok, "other messages are not the view's")

	lineupOf(s).next()
	s.artists.Point(250)

	assert.Nil(t, s.loadArtists(), "a listing from an older generation asks for nothing")

	cmd, _ := s.Update(pageMsg{Err: errWindowLoad, Key: source.LocalKey, Page: catalog.Page[catalog.Artist]{}, Index: 2, Gen: gen})
	assert.Nil(t, cmd)
	assert.NoError(t, s.artists.Err(), "the answer for the listing's own generation is dropped once it is old")
}

// TestArtistsBackAndForth covers moving from an artist to the next and back before the first
// artist's albums land: the canceled answer of the first pick of that artist is dropped rather
// than failing the column, and the albums of the pick made last load.
func TestArtistsBackAndForth(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	files.AlbumLists["artist-0"] = files.AlbumLists["artist-14"]
	s, _ := newArtistsTest(t, boardRows, files)

	page := openActive(s)()
	require.IsType(t, pageMsg{}, page)

	first, ok := s.Update(page)
	require.True(t, ok)

	next, _ := s.Key("j", "")
	back, _ := s.Key("k", "")

	settleArtists(t, s, first)
	settleArtists(t, s, next)
	settleArtists(t, s, back)

	require.NoError(t, s.albums.Err(), "the canceled answer is dropped")
	assert.Equal(t, "artist-0", s.artist.ref)

	length, more := s.albums.Length()
	assert.Equal(t, 5, length, "the albums of the pick made last have loaded")
	assert.False(t, more)
	assert.Len(t, files.AlbumQueries, 3)
}

// TestArtistsFailures covers a failed page of artists, albums or tracks. It shows in its column
// and stops the column from asking again. It marks the source offline.
func TestArtistsFailures(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	files.Err = errWindowLoad
	s, _ := newArtistsTest(t, boardRows, files)

	settleArtists(t, s, openActive(s))

	require.ErrorIs(t, s.artists.Err(), errWindowLoad)
	assert.Nil(t, s.loadArtists(), "a failed listing asks for nothing more")

	require.Contains(t, lineupOf(s).reports, source.LocalKey)
	require.ErrorIs(t, lineupOf(s).reports[source.LocalKey], errWindowLoad, "the source is offline")

	s, _, files = artistsBoardState(t)
	files.Err = errWindowLoad

	pressArtists(t, s, "j")
	require.ErrorIs(t, s.tracksErr, errWindowLoad)
	assert.True(t, s.tracksDone)

	pressArtists(t, s, "left", "j")
	assert.ErrorIs(t, s.albums.Err(), errWindowLoad)
}

// TestArtistsPlayNext covers Play next, which has the album under the album cursor, or the track
// under the track cursor, play right after what plays. On an artist it does nothing.
func TestArtistsPlayNext(t *testing.T) {
	t.Parallel()

	s, ctrl, _ := artistsBoardState(t)
	items := artistsMezzanineItems()

	ctrl.EXPECT().PlayNext(mock.Anything, items).Return(nil).Once()
	ctrl.EXPECT().PlayNext(mock.Anything, items[:1]).Return(nil).Once()

	cmd, ok := s.Update(view.PlayNextMsg{})
	require.True(t, ok)
	settleArtists(t, s, cmd)

	pressArtists(t, s, "right")

	cmd, ok = s.Update(view.PlayNextMsg{})
	require.True(t, ok)
	settleArtists(t, s, cmd)

	s.focus = paneArtists

	cmd, ok = s.Update(view.PlayNextMsg{})
	assert.True(t, ok)
	assert.Nil(t, cmd, "an artist plays nothing next")
}

// TestArtistsRenewTakesNewOrders covers a source that lists its artists in more orders than before
// as its listing changes behind the view, as a server does once gofi holds a copy of its albums.
// The cursor keeps its artist while the order in use stays. An order chosen before the source
// offered it comes into use, and the artists list from the top with nothing picked.
func TestArtistsRenewTakesNewOrders(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	lineup := lineupOf(s)
	row := s.artists.Cursor()

	lineup.list[0].ArtistSorts = []catalog.ArtistSort{catalog.ArtistName}
	lineup.Bump()

	cmd, ok := s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	settleArtists(t, s, tea.Batch(cmd, openActive(s)))
	assert.Equal(t, row, s.artists.Cursor(), "the same order keeps the cursor on its artist")
	require.NotEmpty(t, s.artist.ref)

	s.order.Set(catalog.ArtistAlbums)
	require.Equal(t, catalog.ArtistName, s.order.InUse(), "the source lists no album count order yet")

	lineup.list[0].ArtistSorts = catalog.ArtistSorts()
	lineup.Bump()

	cmd, ok = s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	settleArtists(t, s, tea.Batch(cmd, openActive(s)))
	assert.Equal(t, catalog.ArtistAlbums, s.order.InUse())
	assert.Zero(t, s.artists.Cursor(), "another order lists from the top")
	assert.Equal(t, paneArtists, s.focus)
}

// TestArtistsRenew covers the source's listing changing behind the view, as a scan of the local
// files or a new copy of a server's listings changes it. The view lists it again in place: the
// artist cursor follows its artist to the row the artist moved to, the album cursor stays on its
// album, and the album's tracks are asked for once more. An artist that is gone leaves the cursor
// on its row, which picks the artist now there.
func TestArtistsRenew(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	artistRow, albumRow, asked := s.artists.Cursor(), s.albums.Cursor(), len(files.TrackRefs)

	added := catalog.Artist{Source: source.LocalKey, Ref: "artist-new", Name: "A New Artist", Albums: 1}
	files.ArtistList = append([]catalog.Artist{added}, files.ArtistList...)

	lineupOf(s).Bump()

	cmd, ok := s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	settleArtists(t, s, tea.Batch(cmd, openActive(s)))

	assert.Equal(t, artistRow+1, s.artists.Cursor(), "the cursor follows its artist a row down")
	assert.Equal(t, "artist-14", s.artist.ref)
	assert.Equal(t, albumRow, s.albums.Cursor())
	assert.Equal(t, "album-2", s.album.ref)
	assert.Len(t, s.tracks, 11)
	assert.Equal(t, []string{"album-2"}, files.TrackRefs[asked:], "the album's tracks are asked for once more")
	assert.Equal(t, paneAlbums, s.focus)

	gone := s.artists.Cursor()
	files.ArtistList = append(files.ArtistList[:gone:gone], files.ArtistList[gone+1:]...)

	lineupOf(s).Bump()

	cmd, ok = s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	settleArtists(t, s, tea.Batch(cmd, openActive(s)))

	assert.Equal(t, gone, s.artists.Cursor(), "an artist that is gone leaves the cursor on its row")
	assert.NotEqual(t, "artist-14", s.artist.ref, "the artist now under the cursor is picked")
	assert.False(t, s.artists.Holding())

	lineupOf(s).Bump()

	cmd, ok = s.Update(view.ListingMsg{Why: view.Refreshed})
	require.True(t, ok)
	assert.Nil(t, cmd)
	settleArtists(t, s, openActive(s))
	assert.Zero(t, s.artists.Cursor(), "a refresh lists from the top")
}
