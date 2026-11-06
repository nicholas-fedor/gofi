// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// settleArtists runs cmd and every command the messages it delivers start, until no command is
// left. It feeds the Artists view's own messages to s. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as a tracksMsg, in order.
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
		{name: "older generation", msg: pageMsg{PageMsg: list.PageMsg[media.Artist]{Err: errWindowLoad, Key: source.LocalKey, Page: media.Page[media.Artist]{}, Index: 0, Gen: gen - 1}}},
		{name: "other source", msg: pageMsg{PageMsg: list.PageMsg[media.Artist]{Err: errWindowLoad, Key: "server:1", Page: media.Page[media.Artist]{}, Index: 0, Gen: gen}}},
		{name: "earlier artist pick", msg: albumsMsg{PageMsg: list.PageMsg[media.Album]{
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

	cmd, _ := s.Update(pageMsg{Err: errWindowLoad, Key: source.LocalKey, Page: media.Page[media.Artist]{}, Index: 2, Gen: gen})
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

	files := designtest.ArtistsBoard()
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
