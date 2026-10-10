// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// TestArtistsStaleAnswers covers answers from an older generation, another source or an
// earlier pick being dropped, so they never land in the listing or fail it.
func TestArtistsStaleAnswers(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	_, gen := s.lineup.generation()
	page := sources.Page[sources.Album]{Items: []sources.Album{{Title: "Stale"}}, Total: 1}

	// tests lists answers that must change nothing.
	tests := []struct {
		name string
		msg  tea.Msg
	}{
		{name: "older generation", msg: artistsPageMsg{
			err: errWindowLoad, key: local.Name, page: sources.Page[sources.Artist]{}, index: 0, gen: gen - 1,
		}},
		{name: "other source", msg: artistsPageMsg{
			err: errWindowLoad, key: "server:1", page: sources.Page[sources.Artist]{}, index: 0, gen: gen,
		}},
		{name: "earlier artist pick", msg: artistsAlbumsMsg{
			err: nil, key: local.Name, page: page, index: 0, gen: gen, seq: s.artist.seq - 1,
		}},
		{name: "earlier album pick", msg: artistsTracksMsg{
			err: errWindowLoad, key: local.Name, tracks: nil, gen: gen, seq: s.album.seq - 1,
		}},
	}

	for _, tt := range tests {
		cmd, ok := s.update(tt.msg)
		assert.True(t, ok, tt.name)
		assert.Nil(t, cmd, tt.name)
	}

	assert.NoError(t, s.artists.err)
	assert.NoError(t, s.tracksErr)

	album, _ := s.albums.row(0)
	assert.Equal(t, "Blue Lines", album.Title)

	_, ok := s.update(tea.WindowSizeMsg{Width: 1, Height: 1})
	assert.False(t, ok, "other messages are not the view's")

	s.lineup.bump()
	s.artistList.cursor = 250

	assert.Nil(t, s.loadArtists(), "a listing from an older generation asks for nothing")

	cmd, _ := s.update(artistsPageMsg{
		err: errWindowLoad, key: local.Name, page: sources.Page[sources.Artist]{}, index: 2, gen: gen,
	})
	assert.Nil(t, cmd)
	assert.NoError(t, s.artists.err, "the answer for the listing's own generation is dropped once it is old")
}

// TestArtistsBackAndForth covers moving from an artist to the next and back before the first
// artist's albums land: the canceled answer of the first pick of that artist is dropped rather
// than failing the column, and the albums of the pick made last load.
func TestArtistsBackAndForth(t *testing.T) {
	t.Parallel()

	files := artistsBoardBrowser()
	files.albums["artist-0"] = files.albums["artist-14"]
	s, _ := newArtistsTest(t, artistsRows(36), files)

	page := s.open()()
	require.IsType(t, artistsPageMsg{}, page)

	first, ok := s.update(page)
	require.True(t, ok)

	next, _ := s.key("j")
	back, _ := s.key("k")

	settleArtists(t, s, first)
	settleArtists(t, s, next)
	settleArtists(t, s, back)

	require.NoError(t, s.albums.err, "the canceled answer is dropped")
	assert.Equal(t, "artist-0", s.artist.ref)

	length, more := s.albums.length()
	assert.Equal(t, 5, length, "the albums of the pick made last have loaded")
	assert.False(t, more)
	assert.Len(t, files.albumQueries, 3)
}

// TestArtistsFailures covers a failed page of artists, albums or tracks showing in its column,
// stopping it from asking again, and marking the source offline.
func TestArtistsFailures(t *testing.T) {
	t.Parallel()

	files := artistsBoardBrowser()
	files.err = errWindowLoad
	s, _ := newArtistsTest(t, artistsRows(36), files)

	settleArtists(t, s, s.open())

	require.ErrorIs(t, s.artists.err, errWindowLoad)
	assert.Nil(t, s.loadArtists(), "a failed listing asks for nothing more")

	src, _ := s.lineup.active()
	assert.Equal(t, StatusOffline, src.Status)

	s, _, files = artistsBoardState(t)
	files.err = errWindowLoad

	pressArtists(t, s, "j")
	require.ErrorIs(t, s.tracksErr, errWindowLoad)
	assert.True(t, s.tracksDone)

	pressArtists(t, s, "left", "j")
	assert.ErrorIs(t, s.albums.err, errWindowLoad)
}
