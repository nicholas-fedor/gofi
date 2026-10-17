// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestTrackOpen covers what opening the view asks for and lists: the first page of a source
// that lists its tracks, the note of a source whose browser lists none, and the failure of a
// server that could not be connected, which asks nothing.
func TestTrackOpen(t *testing.T) {
	t.Parallel()

	// tests lists the source to open on, the offsets it should be asked for and the text of the
	// first row.
	tests := []struct {
		name    string
		source  func(t *testing.T) Source
		offsets []int
		want    string
	}{
		{
			name: "lists tracks",
			source: func(t *testing.T) Source {
				t.Helper()

				return trackSource(sources.LocalKey, localName, listingTracks(t, sources.LocalKey, 250, 250))
			},
			offsets: []int{0},
			want:    "Track 0",
		},
		{
			name: "lists no tracks",
			source: func(t *testing.T) Source {
				t.Helper()

				return trackSource(boardServerKey, boardServerName, sourcemocks.NewMockBrowser(t))
			},
			want: "no track listing on Navidrome",
		},
		{
			name: "not connected",
			source: func(t *testing.T) Source {
				t.Helper()

				src := trackSource(boardServerKey, boardServerName, unavailable{err: errTrackLoad})
				src.Err = errTrackLoad

				return src
			},
			want: "× load failed · ctrl+r",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := tt.source(t)
			state, _, _ := newTestTracks(t, listRows(36), &bytes.Buffer{}, src)

			landTrackPages(t, state, state.open())

			if browser, ok := src.Browser.(*fakeTracks); ok {
				assert.Equal(t, tt.offsets, browser.offsets())
			}

			assert.Equal(t, tt.want, firstTrackRow(t, state))
		})
	}
}

// TestTrackOpenNoSource covers opening the view over a source set that holds no source, which
// lists nothing and asks nothing.
func TestTrackOpenNoSource(t *testing.T) {
	t.Parallel()

	state, _, _ := newTestTracks(t, listRows(36), &bytes.Buffer{})

	assert.Nil(t, state.open())
	assert.Empty(t, trackRows(state, 0, listRows(36), &playback.Item{}, &favoriteMarks{}, gofiPalette(t)))
}

// TestTrackOpenFollows covers opening the view again: the same source and generation keep the
// tracks and the cursor without asking again, a refresh lists the source again from its first
// track, and a switch lists the new source.
func TestTrackOpenFollows(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, sources.LocalKey, 250, 250)
	other := listingTracks(t, boardServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, listRows(36), &bytes.Buffer{},
		trackSource(sources.LocalKey, localName, browser), trackSource(boardServerKey, boardServerName, other))

	landTrackPages(t, state, state.open())

	cmd, handled := state.key("j")
	require.True(t, handled)
	require.Nil(t, cmd)

	assert.Nil(t, state.open(), "the pages around the cursor have loaded")
	assert.Equal(t, 1, state.pos.Cursor)
	assert.Equal(t, []int{0}, browser.offsets())

	lineup.refresh()
	landTrackPages(t, state, state.open())
	assert.Equal(t, 0, state.pos.Cursor)
	assert.Equal(t, []int{0, 0}, browser.offsets())

	require.True(t, lineup.next())
	landTrackPages(t, state, state.open())
	assert.Equal(t, boardServerName, state.source)
	assert.Equal(t, "10", countText(state.tracks), "the other source's listing replaces the first")
}

// TestTrackResizeStartsNothing covers a resize asking for nothing before the view opens, and
// nothing for a listing whose generation has ended, while a key press in the view lists the new
// active source.
func TestTrackResizeStartsNothing(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, sources.LocalKey, 250, 250)
	other := listingTracks(t, boardServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, listRows(36), &bytes.Buffer{},
		trackSource(sources.LocalKey, localName, browser), trackSource(boardServerKey, boardServerName, other))

	assert.Nil(t, state.resize(100))
	assert.Empty(t, browser.queries)

	landTrackPages(t, state, state.open())
	require.True(t, lineup.next())

	assert.Nil(t, state.resize(listRows(36)))
	assert.Empty(t, other.queries)

	cmd, handled := state.key("j")
	require.True(t, handled)
	landTrackPages(t, state, cmd)
	assert.Equal(t, boardServerName, state.source)
	assert.Equal(t, []int{0}, other.offsets())
}

// TestTrackCanceledBySwitch covers a page in flight when the source changes: its request ends
// with the generation, and the canceled page is dropped without a log line or a failure row.
func TestTrackCanceledBySwitch(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	browser := listingTracks(t, sources.LocalKey, 250, 250)
	other := listingTracks(t, boardServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, listRows(36), &logs,
		trackSource(sources.LocalKey, localName, browser), trackSource(boardServerKey, boardServerName, other))

	inFlight := state.open()
	require.NotNil(t, inFlight)
	require.True(t, lineup.next())

	msg, ok := inFlight().(trackPageMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, context.Canceled)
	assert.Nil(t, state.land(&msg))

	require.NotNil(t, state.open())
	assert.Equal(t, "◐ loading tracks from Navidrome…", firstTrackRow(t, state))
	assert.Zero(t, logs.Len())
}

// TestTrackLand covers how a page lands: pages of an older generation or another source are
// dropped, a source answering [errors.ErrUnsupported] shows the note and stays connected
// without a log line, and any other failure is logged, shows the failure row and takes the
// source offline.
func TestTrackLand(t *testing.T) {
	t.Parallel()

	page := sources.Page[sources.Track]{Items: trackListing(sources.LocalKey, 3), Total: 3}
	unsupported := fmt.Errorf("load tracks: %w", errors.ErrUnsupported)

	// tests lists the page that lands, the first row it leaves, the source's status after it
	// and whether it is logged.
	tests := []struct {
		name   string
		msg    trackPageMsg
		want   string
		status Status
		logged bool
	}{
		{
			name: "lands", msg: trackPageMsg{err: nil, key: sources.LocalKey, page: page, index: 0, gen: 1},
			want: "Track 0", status: StatusConnected,
		},
		{
			name: "older generation", msg: trackPageMsg{err: errTrackLoad, key: sources.LocalKey, page: page, index: 0, gen: 0},
			want: "◐ loading tracks from Local…", status: StatusUnchecked,
		},
		{
			name: "other source", msg: trackPageMsg{err: errTrackLoad, key: boardServerKey, page: page, index: 0, gen: 1},
			want: "◐ loading tracks from Local…", status: StatusUnchecked,
		},
		{
			name: "unsupported", msg: trackPageMsg{err: unsupported, key: sources.LocalKey, page: page, index: 0, gen: 1},
			want: "no track listing on Local", status: StatusConnected,
		},
		{
			name: "failed", msg: trackPageMsg{err: errTrackLoad, key: sources.LocalKey, page: page, index: 0, gen: 1},
			want: "× load failed · ctrl+r", status: StatusOffline, logged: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			src := trackSource(sources.LocalKey, localName, listingTracks(t, sources.LocalKey, 3, 3))
			src.Status = StatusUnchecked
			state, lineup, _ := newTestTracks(t, listRows(36), &logs, src)

			require.NotNil(t, state.open())
			assert.Nil(t, state.land(&tt.msg))

			active, ok := lineup.active()
			require.True(t, ok)
			assert.Equal(t, tt.status, active.Status)
			assert.Equal(t, tt.want, firstTrackRow(t, state))
			assert.Equal(t, tt.logged, logs.Len() > 0)
		})
	}
}

// TestTrackResize covers a resize keeping the cursor in view and asking for the pages a taller
// list shows.
func TestTrackResize(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 250, 250)
	for range 4 {
		cmd, _ := state.key("pgdown")
		landTrackPages(t, state, cmd)
	}

	require.Equal(t, 100, state.pos.Cursor)
	assert.Equal(t, 76, state.pos.Offset)

	landTrackPages(t, state, state.resize(10))
	assert.Equal(t, 91, state.pos.Offset)

	landTrackPages(t, state, state.resize(100))
	assert.Equal(t, []int{0, 100, 200}, browser.offsets())
}

// TestTracksInModel covers the Tracks view in the model: 3 opens it on the active source's first
// page, the end key pages to the last track and enter plays it, the playback keys keep their
// meaning there, and ] lists the next source from the top.
func TestTracksInModel(t *testing.T) {
	t.Parallel()

	const total = 150

	files := &fakeTracks{
		Browser: listingBrowser(sources.LocalKey, 3, 3), err: nil, listing: trackListing(sources.LocalKey, total), queries: nil,
		total: total,
	}
	server := &fakeTracks{
		Browser: listingBrowser("server:1", 3, 3), err: nil, listing: trackListing("server:1", 5), queries: nil,
		total: 5,
	}
	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files, server)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, tabTracks, m.view.tab)
	assert.Equal(t, []int{0}, files.offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 150")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, total-1, m.view.tracks.pos.Cursor)
	assert.Equal(t, []int{0, paging.DefaultPageSize}, files.offsets(), "the end key loads the last page")

	last := files.listing[total-1].Item()

	ctrl.EXPECT().Play(mock.Anything, []playback.Item{last}, 0).Return(nil).Once()
	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, keyCode(tea.KeySpace))

	pressAndLoad(t, m, keyRune(']'))

	_, gen := m.lineup.generation()

	assert.Equal(t, "server:1", m.view.tracks.sourceKey)
	assert.Equal(t, gen, m.view.tracks.gen)
	assert.Equal(t, 0, m.view.tracks.pos.Cursor, "the next source lists from the top")
	assert.Equal(t, []int{0}, server.offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 5")
}

// TestTracksAddAlbum covers A in the Tracks view: it adds the album of the track under the
// cursor, loaded from the listed source with each item's place on the album, as A does on a
// track in the Artists view, and the load sets the source's status. A track that names no album
// adds nothing.
func TestTracksAddAlbum(t *testing.T) {
	t.Parallel()

	albums := listingBrowser(sources.LocalKey, 3, 3)
	albums.tracks = trackListing(sources.LocalKey, 2)
	albums.tracks[0].Number, albums.tracks[1].Number = 1, 2

	files := &fakeTracks{
		Browser: albums, err: nil, listing: trackListing(sources.LocalKey, 3), queries: nil, total: 3,
	}
	files.listing[1].AlbumRef = "al-1"

	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, tabTracks, m.view.tab)

	_, cmd := m.Update(keyRune('A'))
	assert.Nil(t, cmd, "the first track names no album")

	want := albumQueue(albums.tracks)
	require.Equal(t, 2, want[1].TrackCount)

	ctrl.EXPECT().Add(mock.Anything, want).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('A'))

	assert.Equal(t, []string{"al-1"}, albums.refs)
	assert.Equal(t, StatusConnected, m.lineup.all()[0].Status)
}
