// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// fakePlaylists is a source's browser that lists no albums and serves playlists from memory, as
// YouTube's does, and records what it is asked.
type fakePlaylists struct {
	*fakeBrowser

	// listErr fails the playlist calls when set.
	listErr error
	// playlists holds the playlists, in the account's order.
	playlists []sources.Playlist
	// videos are the videos PlaylistTracks returns for any playlist.
	videos []sources.Track
	// pages records the playlist queries, in order.
	pages []sources.ListQuery
	// lists records the playlist refs PlaylistTracks was asked for, in order.
	lists []string
}

// fakePlaylists lists playlists as YouTube does.
var _ sources.PlaylistBrowser = (*fakePlaylists)(nil)

// errPlaylists fails the fake's playlist calls.
var errPlaylists = errors.New("fake: playlists unavailable")

// Playlists records the query and returns its page of the playlists.
func (f *fakePlaylists) Playlists(_ context.Context, q sources.ListQuery) (sources.Page[sources.Playlist], error) {
	f.pages = append(f.pages, q)

	if f.listErr != nil {
		return sources.Page[sources.Playlist]{}, f.listErr
	}

	first := min(q.Offset, len(f.playlists))
	last := min(first+q.Limit, len(f.playlists))

	return sources.Page[sources.Playlist]{Items: f.playlists[first:last], Total: len(f.playlists)}, nil
}

// PlaylistTracks records the playlist and returns the videos.
func (f *fakePlaylists) PlaylistTracks(_ context.Context, playlist string) ([]sources.Track, error) {
	f.lists = append(f.lists, playlist)

	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.videos, nil
}

// newFakePlaylists returns a source that lists no albums and the first three of the YouTube
// board's playlists, each holding Liked Music's videos.
func newFakePlaylists() *fakePlaylists {
	all := boardPlaylistPage().Items[:3]
	playlists := make([]sources.Playlist, 0, len(all))

	for i := range all {
		playlists = append(playlists, sources.Playlist{
			Source: boardYouTubeKey, Ref: all[i].Ref, Title: all[i].Title, Owner: all[i].Artist, Count: all[i].Tracks,
			Duration: all[i].Duration,
		})
	}

	return &fakePlaylists{
		fakeBrowser: listingBrowser(boardYouTubeKey, 0, 0), playlists: playlists, videos: likedVideos()[:20],
	}
}

// playlistsModel builds a 120x36 model over the board's local albums and a YouTube source that
// lists playlists, with the local files active and their first page landed. Both search through
// a fakeSearcher that finds nothing until a test gives it a reply.
//
// Parameters:
//   - t: the test.
//   - lister: the YouTube source's browser.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func playlistsModel(t *testing.T, lister *fakePlaylists) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := listingBrowser(local.Name, 0, designAlbumCount)
	files.listing = designAlbums()

	srcs := []Source{
		{
			Browser: files, Searcher: &fakeSearcher{reply: answerWith(0, sources.Results{}, nil)}, Key: local.Name,
			Name: localName, Kind: local.Name, Status: StatusConnected, InSearch: true,
		},
		{
			Browser: lister, Searcher: &fakeSearcher{reply: answerWith(0, sources.Results{}, nil)}, Key: boardYouTubeKey,
			Name: youtubeDisplay, Kind: accounts.KindYouTube, Sorts: []sources.AlbumSort{sources.SortAdded},
			Status: StatusUnchecked, InSearch: true,
		},
	}

	ctrl := mocks.NewMockControls(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Sources: srcs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, ctrl
}

// TestPlaylistsInAlbums covers the Albums tab of a source that lists playlists and no albums: its
// first page of albums comes back empty, so the tab lists the playlists, titled and counted as
// Playlists, the sidebar counts them, and a adds the videos of the playlist under the cursor,
// each naming the playlist as its album. Switching back to the local files lists albums again,
// and ctrl+r on the source lists the playlists again.
func TestPlaylistsInAlbums(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	ctrl.EXPECT().Add(mock.Anything, playlistQueue(lister.videos, lister.playlists[1].Ref)).Return(nil).Once()

	pressAndLoad(t, m, keyRune(']'))

	assert.True(t, m.view.playlists)
	assert.Len(t, lister.queries, 1, "one page of albums tells the source lists none")
	assert.Equal(t, []sources.ListQuery{{Offset: 0, Limit: defaultPageSize}}, lister.pages)

	frame := plainFrame(m)
	rows := splitFrame(m)
	assert.Contains(t, rows[fullTop], "╭─ Playlists 3 ──  ≡ List  ▦ Grid  ─", "the toolbar keeps the place the Albums title gives it")
	assert.Contains(t, frame, "Playlist")
	assert.Contains(t, frame, "Late Night Trip Hop")
	assert.Contains(t, frame, "1,287   96:14:37")
	assert.NotContains(t, frame, "No albums yet")

	count, counted := m.lineup.total(boardYouTubeKey)
	assert.True(t, counted)
	assert.Equal(t, 3, count, "the sidebar counts the playlists")

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('a'))
	assert.Equal(t, []string{lister.playlists[1].Ref}, lister.lists, "a loads the playlist under the cursor")

	pressAndLoad(t, m, keyRune('['))
	assert.False(t, m.view.playlists, "the local files list albums")
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Albums 1,046 ─")

	pressAndLoad(t, m, keyRune(']'))
	pressAndLoad(t, m, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	assert.True(t, m.view.playlists, "a refresh finds the playlists again")
	assert.Len(t, lister.pages, 3)
}

// TestPlaylistDetailInModel covers enter on a playlist, which opens its detail and loads its
// videos through PlaylistTracks, enter there, which plays the playlist from the video under the
// cursor, and esc, which goes back to the playlists.
func TestPlaylistDetailInModel(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistQueue(lister.videos, boardLikedRef)

	ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

	pressAndLoad(t, m, keyRune(']'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	require.NotNil(t, m.view.detail)
	assert.True(t, m.view.detail.playlist)
	assert.Equal(t, []string{boardLikedRef}, lister.lists)
	assert.Empty(t, lister.refs, "the detail asks for the playlist's videos, not an album's tracks")

	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Albums › Liked Music")
	assert.Contains(t, plainFrame(m), "20 videos  ·  27 h 48 min")
	assert.Contains(t, plainFrame(m), "Channel")
	assert.Contains(t, plainFrame(m), "1–15 of 20")

	pressAndLoad(t, m, keyRune('j'))
	assert.Nil(t, press(t, m, keyCode(tea.KeyEnter)))

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Nil(t, m.view.detail)
	assert.True(t, m.view.playlists, "the playlists show again")
}

// TestPlaylistsEmptyAndFailed covers a source with no playlists, which reads No playlists yet,
// a listing that fails, which reads the failure, and a playlist whose videos do not load, which
// a toast names.
func TestPlaylistsEmptyAndFailed(t *testing.T) {
	t.Parallel()

	empty := newFakePlaylists()
	empty.playlists = nil

	m, _ := playlistsModel(t, empty)
	pressAndLoad(t, m, keyRune(']'))
	assert.Contains(t, plainFrame(m), noPlaylistsCopy)
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 0 ──")

	failing := newFakePlaylists()
	failing.listErr = errPlaylists

	m, _ = playlistsModel(t, failing)
	pressAndLoad(t, m, keyRune(']'))
	assert.Contains(t, plainFrame(m), "× load failed · ctrl+r")
	assert.Equal(t, StatusOffline, m.lineup.list[1].Status)

	lister := newFakePlaylists()

	m, _ = playlistsModel(t, lister)
	pressAndLoad(t, m, keyRune(']'))

	lister.listErr = errPlaylists

	pressAndLoad(t, m, keyRune('a'))
	assert.Contains(t, plainFrame(m), toastPlaylistTitle)
}

// TestListsPlaylists covers when a page of albums makes the Albums tab list playlists: only the
// first page, empty, of every album of a source that lists playlists, while playlists do not show
// already.
func TestListsPlaylists(t *testing.T) {
	t.Parallel()

	lists := Source{Browser: newFakePlaylists(), Key: boardYouTubeKey}
	albums := Source{Browser: listingBrowser(local.Name, 0, 0), Key: local.Name}
	empty := albumPageMsg{page: sources.Page[sources.Album]{Items: nil, Total: 0}}

	// tests lists a source, the state and a page, with whether the page makes playlists show.
	tests := []struct {
		src  *Source
		vw   view
		msg  albumPageMsg
		name string
		want bool
	}{
		{name: "empty first page", src: &lists, msg: empty, want: true},
		{name: "a source without playlists", src: &albums, msg: empty, want: false},
		{name: "playlists show already", src: &lists, vw: view{playlists: true}, msg: empty, want: false},
		{name: "an artist's albums", src: &lists, vw: view{artist: artistFilter{ref: "a", name: "A"}}, msg: empty},
		{name: "a failure", src: &lists, msg: albumPageMsg{err: errPlaylists}, want: false},
		{name: "a later page", src: &lists, msg: albumPageMsg{index: 1}, want: false},
		{
			name: "albums", src: &lists, want: false,
			msg: albumPageMsg{page: sources.Page[sources.Album]{Items: designAlbums()[:1], Total: 1}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, listsPlaylists(tt.src, &tt.vw, &tt.msg))
		})
	}
}

// TestStalePlaylistPages covers a page of the other listing landing after the Albums tab changed
// what it lists: it is dropped, so albums never land among playlists or the other way round.
func TestStalePlaylistPages(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, keyRune(']'))

	_, gen := m.lineup.generation()
	page := listingPage(designAlbums(), 0, designAlbumCount)

	assert.Nil(t, m.landAlbums(&albumPageMsg{key: boardYouTubeKey, page: page, gen: gen, playlists: false}))

	length, _ := m.view.albums.length()
	assert.Equal(t, 3, length, "the albums page is dropped")
}

// TestPlaylistHelpers covers the row a playlist lands as, the queue items of its videos, which
// name it as their album, the playing marker those items give it, and the loads a source
// without playlists refuses.
func TestPlaylistHelpers(t *testing.T) {
	t.Parallel()

	playlist := sources.Playlist{
		Source: boardYouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31, Duration: hms(1, 58, 44),
	}

	row := playlistAlbum(&playlist)
	assert.Equal(t, sources.Album{
		Source: boardYouTubeKey, Ref: "PL1", Title: "Running", Artist: "nick", Tracks: 31, Duration: hms(1, 58, 44),
	}, row)

	videos := likedVideos()[:2]
	items := playlistQueue(videos, "PL1")
	require.Len(t, items, 2)
	assert.Equal(t, videos[1].Ref, items[1].Ref)
	assert.Equal(t, "PL1", items[1].AlbumRef)
	assert.True(t, playsFromPlaylist(&items[0], &row))

	other := items[0]
	other.Source = "youtube:6"
	assert.False(t, playsFromPlaylist(&other, &row), "another account's playlist is not the one playing")
	assert.False(t, playsFromPlaylist(&playback.Item{}, &sources.Album{}), "nothing plays from no playlist")

	m, _ := playlistsModel(t, newFakePlaylists())
	files, _ := m.lineup.byKey(local.Name)
	assert.Nil(t, m.loadPlaylist(&files, "PL1", addAll), "the local files list no playlists")
	assert.Nil(t, m.fetchPlaylists(&files, []int{0}))
	assert.Nil(t, m.foundPlaylist("gone:1", "PL1", addAll), "no source has the key")
}
