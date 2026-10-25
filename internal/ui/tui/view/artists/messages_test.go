// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestArtistsStaleAnswers covers answers from an older generation, another source or an
// earlier pick being dropped, so they never land in the listing or fail it.
func TestArtistsStaleAnswers(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	_, gen := lineupOf(s).Generation()
	page := media.Page[media.Album]{Items: []media.Album{{Title: "Stale"}}, Total: 1}

	// tests lists answers that must change nothing.
	tests := []struct {
		name string
		msg  tea.Msg
	}{
		{name: "older generation", msg: pageMsg{
			err: errWindowLoad, key: sources.LocalKey, page: media.Page[media.Artist]{}, index: 0, gen: gen - 1,
		}},
		{name: "other source", msg: pageMsg{
			err: errWindowLoad, key: "server:1", page: media.Page[media.Artist]{}, index: 0, gen: gen,
		}},
		{name: "earlier artist pick", msg: albumsMsg{
			err: nil, key: sources.LocalKey, page: page, index: 0, gen: gen, seq: s.artist.seq - 1,
		}},
		{name: "earlier album pick", msg: tracksMsg{
			err: errWindowLoad, key: sources.LocalKey, tracks: nil, gen: gen, seq: s.album.seq - 1,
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
	s.artistList.Cursor = 250

	assert.Nil(t, s.loadArtists(), "a listing from an older generation asks for nothing")

	cmd, _ := s.Update(pageMsg{
		err: errWindowLoad, key: sources.LocalKey, page: media.Page[media.Artist]{}, index: 2, gen: gen,
	})
	assert.Nil(t, cmd)
	assert.NoError(t, s.artists.Err(), "the answer for the listing's own generation is dropped once it is old")
}

// TestArtistsBackAndForth covers moving from an artist to the next and back before the first
// artist's albums land: the canceled answer of the first pick of that artist is dropped rather
// than failing the column, and the albums of the pick made last load.
func TestArtistsBackAndForth(t *testing.T) {
	t.Parallel()

	files := designtest.ArtistsBoard()
	files.AlbumLists["artist-0"] = files.AlbumLists["artist-14"]
	s, _ := newArtistsTest(t, boardRows, files)

	page := openActive(s)()
	require.IsType(t, pageMsg{}, page)

	first, ok := s.Update(page)
	require.True(t, ok)

	next, _ := s.Key("j")
	back, _ := s.Key("k")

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

// TestArtistsFailures covers a failed page of artists, albums or tracks showing in its column,
// stopping it from asking again, and marking the source offline.
func TestArtistsFailures(t *testing.T) {
	t.Parallel()

	files := designtest.ArtistsBoard()
	files.Err = errWindowLoad
	s, _ := newArtistsTest(t, boardRows, files)

	settleArtists(t, s, openActive(s))

	require.ErrorIs(t, s.artists.Err(), errWindowLoad)
	assert.Nil(t, s.loadArtists(), "a failed listing asks for nothing more")

	require.Contains(t, lineupOf(s).reports, sources.LocalKey)
	require.ErrorIs(t, lineupOf(s).reports[sources.LocalKey], errWindowLoad, "the source is offline")

	s, _, files = artistsBoardState(t)
	files.Err = errWindowLoad

	pressArtists(t, s, "j")
	require.ErrorIs(t, s.tracksErr, errWindowLoad)
	assert.True(t, s.tracksDone)

	pressArtists(t, s, "left", "j")
	assert.ErrorIs(t, s.albums.Err(), errWindowLoad)
}
