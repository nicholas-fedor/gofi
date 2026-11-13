// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/lineup"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
)

// fakePlaylists is a source's browser that lists no albums and serves playlists from memory, as
// YouTube's does. It records what it is asked.
type fakePlaylists struct {
	*fakeBrowser

	// listErr fails the playlist calls when set.
	listErr error
	// playlists holds the playlists, in the account's order.
	playlists []catalog.Playlist
	// videos are the videos PlaylistTracks returns for any playlist.
	videos []catalog.Track
	// pages records the playlist queries, in order.
	pages []catalog.ListQuery
	// lists records the playlist refs PlaylistTracks was asked for, in order.
	lists []string
}

// fakePlaylists lists playlists as YouTube does.
var _ source.PlaylistBrowser = (*fakePlaylists)(nil)

// errPlaylists fails the fake's playlist calls.
var errPlaylists = errors.New("fake: playlists unavailable")

// Playlists records the query and returns its page of the playlists.
func (f *fakePlaylists) Playlists(_ context.Context, q catalog.ListQuery) (catalog.Page[catalog.Playlist], error) {
	f.pages = append(f.pages, q)

	if f.listErr != nil {
		return catalog.Page[catalog.Playlist]{}, f.listErr
	}

	first := min(q.Offset, len(f.playlists))
	last := min(first+q.Limit, len(f.playlists))

	return catalog.Page[catalog.Playlist]{Items: f.playlists[first:last], Total: len(f.playlists)}, nil
}

// PlaylistTracks records the playlist and returns the videos.
func (f *fakePlaylists) PlaylistTracks(_ context.Context, playlist string) ([]catalog.Track, error) {
	f.lists = append(f.lists, playlist)

	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.videos, nil
}

// newFakePlaylists returns a source that lists no albums and the first three of the YouTube
// board's playlists, each holding Liked Music's first twenty videos.
func newFakePlaylists() *fakePlaylists {
	return &fakePlaylists{
		fakeBrowser: listingBrowser(boardYouTubeKey, 0, 0), playlists: playliststest.YouTubePlaylistRows()[:3],
		videos: playliststest.LikedTracks()[:20],
	}
}

// playlistsModel builds a 120x36 model over the board's local albums and a YouTube source that
// lists playlists alone. The local files are active, with their first page landed. Both search
// through a fakeSearcher that finds nothing until a test gives it a reply.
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

	return playlistsModelWith(t, nil, youtubeLister(lister))
}

// playlistsModelWith builds a 120x36 model over the board's local albums and more sources, with
// gofi's own playlists from own. The local files are active, with their first page landed.
//
// Parameters:
//   - t: the test.
//   - own: gofi's own playlists, or nil for none.
//   - more: the sources after the local files, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func playlistsModelWith(t *testing.T, own *playlists.Library, more ...source.Connection) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := listingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.listing = library.BoardAlbums()

	srcs := append([]source.Connection{{
		Browser: files, Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}, Key: source.LocalKey,
		Name: localName, Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
	}}, more...)

	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed: srcs, Playlists: own, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, ctrl
}

// youtubeLister returns the YouTube source of the playlists tests, which lists playlists alone
// through lister.
//
// Parameters:
//   - lister: the source's browser.
//
// Returns:
//   - source.Connection: the source.
func youtubeLister(lister *fakePlaylists) source.Connection {
	return source.Connection{
		Browser: lister, Lists: lister, Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)},
		Key: boardYouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
		Sorts: []catalog.AlbumSort{catalog.SortAdded}, Status: source.StatusUnchecked, InSearch: true, PlaylistsOnly: true,
	}
}

// playlistServer returns a server of the playlists tests, which lists albums and playlists through
// lister.
//
// Parameters:
//   - key: the server's key.
//   - name: the server's name.
//   - lister: the server's browser.
//
// Returns:
//   - source.Connection: the source.
func playlistServer(key, name string, lister *fakePlaylists) source.Connection {
	return source.Connection{
		Browser: lister, Lists: lister, Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)},
		Key: key, Name: name, Kind: "subsonic", Label: "Subsonic", Status: source.StatusConnected, InSearch: true,
	}
}

// boardPlaylistsView returns the Playlists view of a board of width by height cells, listing one
// source. The view holds gofi's own playlists from lib. Its first page has landed, and the cursor
// is on a row. The rows of gofi's own lists name their sources as the Playlists boards' sidebar
// lists them. Recently played counts from [playliststest.RecentNow]. The built-in lists are src's when
// it is gofi's own playlists.
//
// Parameters:
//   - t: the test.
//   - width: the board's width.
//   - height: the board's height.
//   - src: the source the view lists.
//   - lib: gofi's own playlists, or nil.
//   - cursor: the row under the cursor.
//
// Returns:
//   - *playlistsview.State: the view.
func boardPlaylistsView(
	t *testing.T, width, height int, src playlistsview.Source, lib playlistsview.Library, cursor int,
) *playlistsview.State {
	t.Helper()

	var builtins playlistsview.Builtins
	if lister, ok := src.Lists.(*playliststest.PlaylistLister); ok && src.Key == source.PlaylistsKey {
		builtins = lister
	}

	log := zerolog.Nop()
	set := lineup.New(t.Context(), sourcelist.NewFollower(nil))
	s := playlistsview.New(&panel.Runtime{
		Ctx: t.Context(), Run: ask.Under(t.Context()), Player: mocks.NewMockControls(t),
		Lineup:    set.Tab(sourcelist.CountPlaylists, &log, playlistsview.Title),
		Favorites: nil, Call: nil, Load: nil, State: nil, Gone: nil, Now: playliststest.RecentNow,
	}, playlistsview.Deps{
		Library: lib, Builtins: builtins, Sources: func() []playlistsview.Source { return boardPlaylistSources(src) },
		Load: nil, SourceName: func(key string) string { return sidebarName(playlistsLineup(), (*accountstest.Accounts)(nil), key) },
	})

	settlePlaylists(t, s, s.Resize(layout.Rect{
		Col: 0, Row: 0, Width: chrome.MainPanel(width, height).Width, Height: chrome.PanelHeight(height),
	}))
	settlePlaylists(t, s, s.Choose(src.Key))

	if cursor > 0 {
		cmd, ok := s.Click(playlistsview.RowZone{Index: cursor})
		require.True(t, ok)
		settlePlaylists(t, s, cmd)
	}

	return s
}

// boardPlaylistSources returns the sources the Playlists boards' source menu lists, with src's
// playlists at its own key, or src alone after them when the menu does not list it.
//
// Parameters:
//   - src: the source the board's view lists.
//
// Returns:
//   - []playlistsview.Source: the sources, in the menu's order.
func boardPlaylistSources(src playlistsview.Source) []playlistsview.Source {
	menu := boardPlaylistMenu()
	listed := make([]playlistsview.Source, 0, len(menu)+1)
	found := false

	for _, entry := range menu {
		item := playlistsview.Source{
			Lists: nil, Warm: nil, Refresh: nil, Key: entry.Key, Name: entry.Name, Count: entry.Count,
			Status: entry.Status, Counted: entry.Counted,
		}

		if entry.Key == src.Key {
			item.Lists, item.Warm, item.Name, found = src.Lists, src.Warm, src.Name, true
		}

		listed = append(listed, item)
	}

	if !found {
		listed = append(listed, src)
	}

	return listed
}

// openBoardPlaylist opens the detail of the playlist under a Playlists view's cursor and lands its
// tracks. Then it moves the detail's cursor down to a track.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cursor: the track under the detail's cursor.
func openBoardPlaylist(t *testing.T, s *playlistsview.State, cursor int) {
	t.Helper()

	cmd, _ := s.Key(keymap.Enter, "")
	settlePlaylists(t, s, cmd)
	require.True(t, s.Loaded())

	for range cursor {
		cmd, _ = s.Key(keymap.Down, "")
		settlePlaylists(t, s, cmd)
	}
}

// settlePlaylists runs cmd and every command it leads to, handing each message to the Playlists
// view. The pages and tracks the view asks for land that way.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the command, or nil.
func settlePlaylists(t *testing.T, s *playlistsview.State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			follow, _ := s.Update(msg)
			pending = append(pending, follow)
		}
	}
}

// refChecker tells whether a playlist entry can still play by its ref. An entry whose ref starts
// with gone has lost its source. One whose ref starts with missing has lost its file. Every other
// entry can play.
type refChecker struct{}

// refChecker tells the TUI tests' entries apart.
var _ playlists.Checker = refChecker{}

// Check returns each item's availability by its ref.
func (refChecker) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(items))

	for i := range items {
		switch {
		case strings.HasPrefix(items[i].Ref, "gone"):
			found = append(found, availability.SourceGone)
		case strings.HasPrefix(items[i].Ref, "missing"):
			found = append(found, availability.Missing)
		default:
			found = append(found, availability.Available)
		}
	}

	return found, nil
}

// ownTestLibrary returns gofi's own playlists in a database of the test's own, which tell the
// entries apart as refChecker does.
func ownTestLibrary(t *testing.T) *playlists.Library {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	lib := playlists.NewLibrary(db)
	lib.UseChecker(refChecker{})

	return lib
}

// ownEntries returns the entries of the gofi playlist of the tests: a local track, one whose
// server is gone, one whose file is missing, and another local track.
func ownEntries() []queue.Item {
	// entry builds an entry's item.
	entry := func(key, ref, title string) queue.Item {
		return queue.Item{Source: key, Ref: ref, Title: title, Artist: "Massive Attack", Album: "Mezzanine"}
	}

	return []queue.Item{
		entry(source.LocalKey, "/music/angel.flac", "Angel"),
		entry("subsonic:9", "gone-1", "Risingson"),
		entry(source.LocalKey, "missing-1", "Teardrop"),
		entry(source.LocalKey, "/music/dissolved.flac", "Dissolved Girl"),
	}
}

// playlistItems returns the queue items that play a playlist's tracks, each naming the playlist as
// where it was queued from.
//
// Parameters:
//   - tracks: the playlist's tracks.
//   - from: the playlist.
//
// Returns:
//   - []queue.Item: one item per track.
func playlistItems(tracks []catalog.Track, from catalog.Origin) []queue.Item {
	items := make([]queue.Item, 0, len(tracks))

	for i := range tracks {
		item := queue.ItemOf(tracks[i])

		item.From = from

		items = append(items, item)
	}

	return items
}
