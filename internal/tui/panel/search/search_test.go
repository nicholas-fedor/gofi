// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// searchFakes holds the browser and the searcher of each source a search rig lists, by key.
type searchFakes struct {
	// browsers are the sources' browsers.
	browsers map[string]*library.AlbumsBrowser
	// searchers are the sources' searchers.
	searchers map[string]*library.Searcher
}

// match is the row of the Search view's results under the cursor, as the frame shows it.
type match struct {
	// title is the name or title the row shows.
	title string
	// label is the label of the row's kind of match, such as ALBUMS or VIDEOS.
	label string
	// group is the name of the source whose group the row belongs to.
	group string
}

// Keys of the servers the search rig lists, as the search boards name them.
const (
	// jellyfinKey is the key of the Jellyfin server.
	jellyfinKey = accounts.JellyfinKey
	// navidromeKey is the key of the Navidrome server.
	navidromeKey = library.SearchNavidromeKey
	// plexKey is the key of the Plex server, which is out of search.
	plexKey = library.SearchPlexKey
)

// Limits of the matches of each kind a search asks each source for, as the Search view asks them.
const (
	// allLimit is the most a search of every source asks.
	allLimit = 10
	// scopeLimit is the most a search of one source asks.
	scopeLimit = 50
)

// Text the frame shows of the Search view.
const (
	// searchCrumb is the header's breadcrumb while the Search view shows.
	searchCrumb = "gofi › Search"
	// searchPanel is the top left corner of the Search view's panel.
	searchPanel = "╭─ Search"
	// sidebarPanel is the top left corner of the sidebar.
	sidebarPanel = "╭─ Library"
	// titleInset is how far the results' titles start right of the panel's left border.
	titleInset = 2
)

// tabTitles are the names the tab strip and the breadcrumb give the tabs.
var tabTitles = map[panelview.TabNumber]string{
	panelview.TabArtists: "Artists", panelview.TabAlbums: "Albums", panelview.TabTracks: "Tracks",
	panelview.TabPlaylists: "Playlists", panelview.TabQueue: "Queue", panelview.TabRadio: "Radio",
	panelview.TabSources: "Sources",
}

// TestFindKind covers the kind of match a find asks for on each view.
//
// A view that lists artists, albums or tracks finds that kind. The other views have no find.
func TestFindKind(t *testing.T) {
	t.Parallel()

	// tests lists each view with its kind, and whether it has a find.
	tests := []struct {
		open panelview.TabNumber
		kind catalog.Kind
		ok   bool
	}{
		{open: panelview.TabAlbums, kind: catalog.KindAlbums, ok: true},
		{open: panelview.TabArtists, kind: catalog.KindArtists, ok: true},
		{open: panelview.TabTracks, kind: catalog.KindTracks, ok: true},
		{open: panelview.TabQueue, kind: catalog.KindAll, ok: false},
		{open: panelview.TabRadio, kind: catalog.KindAll, ok: false},
		{open: panelview.TabSources, kind: catalog.KindAll, ok: false},
	}

	for _, tt := range tests {
		t.Run(tabTitles[tt.open], func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r, _ := searchModelWith(t, rig.Config{
					Settings: nil, Options: func(opts *assembly.Options) { opts.Accounts = accounts.NewSourceAdmin() },
					Sources: nil, HoldTimers: false,
				})

				r.Press(tt.open.Key(), "f")

				if !tt.ok {
					assert.False(t, showing(r), "the view has no find")
					assert.Contains(t, headerRow(r), "gofi › "+tabTitles[tt.open])

					return
				}

				require.True(t, showing(r))
				assert.Contains(t, headerRow(r), "Local · "+tt.kind.String()+" ▾")
			})
		})
	}
}

// TestFind covers f on each list at 120x36 and 200x50.
//
// It opens the Search view with the input in focus. The find is scoped to the active source and the
// list's kind, which the search box names. The source is asked, and its answer keeps that kind
// alone. Esc goes back to the list with the search asking every kind of every source again.
func TestFind(t *testing.T) {
	t.Parallel()

	// tests lists each view's key with the view, its kind, the scope the box names, and the
	// heading and count of the one kind its results show.
	tests := []struct {
		scope, heading, count string
		key                   rune
		open                  panelview.TabNumber
		kind                  catalog.Kind
	}{
		{key: '2', open: panelview.TabAlbums, kind: catalog.KindAlbums, scope: "Local · albums ▾", heading: "ALBUMS", count: "6"},
		{key: '1', open: panelview.TabArtists, kind: catalog.KindArtists, scope: "Local · artists ▾", heading: "ARTISTS", count: "1"},
		{key: '3', open: panelview.TabTracks, kind: catalog.KindTracks, scope: "Local · tracks ▾", heading: "TRACKS", count: "36"},
	}

	headings := []string{"ARTISTS", "ALBUMS", "TRACKS"}

	for _, size := range [][2]int{{120, 36}, {200, 50}} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%s %dx%d", tabTitles[tt.open], size[0], size[1]), func(t *testing.T) {
				t.Parallel()

				synctest.Test(t, func(t *testing.T) {
					r, fakes := searchModel(t)
					fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

					r.Size(size[0], size[1])
					r.Press(string(tt.key), "f")

					require.True(t, showing(r))
					assert.True(t, typing(t, r), "the input has focus")
					assert.Contains(t, headerRow(r), tt.scope)

					landed(t, r, typed(r, "boards"))

					frame := r.Frame()
					assert.Contains(t, frame, "Local "+tt.count+" ")
					assert.Contains(t, frame, tt.heading+" "+tt.count)

					for _, heading := range headings {
						if heading != tt.heading {
							assert.NotContains(t, frame, heading+" ", "the find keeps one kind")
						}
					}

					r.Press("esc")
					assert.False(t, showing(r), "esc goes back to the list")
					assert.Contains(t, headerRow(r), "gofi › "+tabTitles[tt.open])

					r.Press("/")
					assert.Contains(t, headerRow(r), "all sources ▾", "the scope from before the find comes back")
					assert.NotContains(t, headerRow(r), " · ", "the search asks every kind again")
				})
			})
		}
	}
}

// TestFindNowhere covers f on a view with no find doing nothing.
func TestFindNowhere(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := searchModel(t)

		for _, each := range []panelview.TabNumber{panelview.TabQueue, panelview.TabRadio} {
			r.Press(each.Key(), "f")
			assert.False(t, showing(r), "view %s has no find", tabTitles[each])
		}
	})
}

// TestFindScopeKeys covers the scope keys in a find.
//
// [ and ] move along the sources and every source with the kind kept. Left scopes the find to every
// source with the kind kept, which half the box holds whole at 120 columns. Esc from the results
// and then from the input brings back the scope the search had before the find.
//
// The search is scoped to Navidrome before the find, by ] from the results of a search that is then
// closed.
func TestFindScopeKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

		r.Size(120, 36)

		searched(t, r, "boards")
		r.Press("down", "]", "]", "]")
		require.Contains(t, headerRow(r), "Navidrome ▾")
		r.Press("esc", "esc")
		require.False(t, showing(r))

		r.Press("f")
		landed(t, r, typed(r, "boards"))
		r.Press("tab")

		// steps lists each scope key with the scope the box names after it.
		steps := []struct {
			key   string
			scope string
		}{
			{key: "]", scope: "Jellyfin · albums ▾"},
			{key: "[", scope: "Local · albums ▾"},
			{key: "left", scope: "all sources · albums ▾"},
			{key: "[", scope: "Plex · albums ▾"},
		}

		for _, step := range steps {
			r.Press(step.key)
			assert.Contains(t, headerRow(r), step.scope, "after %q", step.key)
		}

		r.Press("esc")
		require.True(t, typing(t, r))
		r.Press("esc")
		assert.False(t, showing(r))

		r.Press("/")
		assert.Contains(t, headerRow(r), "Navidrome ▾", "the scope from before the find comes back")
		assert.NotContains(t, headerRow(r), " · ", "the search asks every kind again")
	})
}

// TestFindPlaylists covers f on the Playlists view.
//
// The find asks the view's source for playlists alone, which the search box names after the source.
// Its answer keeps every one of the playlists, as a search of one source shows. No search reaches
// gofi's own playlists, so they have no find.
func TestFindPlaylists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		youtube := emptySearcher()
		youtube.Reply = library.AnswerWith(0, library.YouTubeSearchResults(), nil)

		r := playlistsRig(t, nil, youtubeLister(youtube, newPlaylistLister()))

		r.Press(panelview.TabPlaylists.Key(), "f")

		assert.Contains(t, headerRow(r), "YouTube · playlists ▾")

		landed(t, r, typed(r, "teardrop"))

		frame := r.Frame()
		assert.Contains(t, frame, "PLAYLISTS 10")
		assert.NotContains(t, frame, "VIDEOS")
		assert.Contains(t, frame, "Bristol Sound", "one source shows every playlist it found")

		own := playlistsRig(t, playlists.NewLibrary(ownStore(t), queuetest.Empty))
		own.Press(panelview.TabPlaylists.Key(), "f")
		assert.False(t, showing(own), "gofi's own playlists have no find")
	})
}

// TestSearchTypingIsolation covers the input taking every key that types while it has focus.
//
// The playback, tab, scope and add keys type into the query. ctrl+r, ctrl+s and the arrows do
// nothing. No controller call is made, which the mock with no expectations checks. Backspace
// deletes the last character, and a paste lands on one line. ctrl+c still quits.
//
// ctrl+r refreshing nothing shows as no page asked again of the local files. The tab staying shows
// once esc closes the Search view at the end.
func TestSearchTypingIsolation(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		pages := len(fakes.browsers[source.LocalKey].Queries)

		r.Press("/")

		// The keys that would play, switch tab, change source, add, refresh, open the menu or seek
		// outside the input. The arrows follow, which have no row to move to.
		r.Press(
			"q", "space", "2", "[", "]", "a", "s", "n", "m", "+", "ctrl+r", "ctrl+s",
			"left", "right", "up", "down",
		)

		assert.Contains(t, headerRow(r), "▎/ q 2[]asnm+▏")
		assert.True(t, showing(r))
		assert.True(t, typing(t, r), "down has no row to move to")
		assert.False(t, menuOpen(r))
		assert.Len(t, fakes.browsers[source.LocalKey].Queries, pages, "ctrl+r refreshed nothing")

		r.Press("backspace")
		assert.Contains(t, headerRow(r), "▎/ q 2[]asnm▏")

		r.Send(tea.PasteMsg{Content: " boards\nof\tcanada"})
		assert.Contains(t, headerRow(r), " boards of canada▏", "the paste lands on one line")

		quit := r.Update(r.Key("ctrl+c"))
		require.NotNil(t, quit)
		assert.IsType(t, tea.QuitMsg{}, quit())

		r.Press("esc")
		assert.Contains(t, headerRow(r), "gofi › Albums", "the tab stays")
	})
}

// TestSearchFocus covers moving between the input and the results.
//
// Down, tab and enter move into the results once a row shows, keeping the cursor on the first row.
// Up on the first row, esc and / move back. A paste types only while the input has focus.
func TestSearchFocus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

		searched(t, r, "boards")

		artist, album := library.SearchArtist, library.SearchResults().Albums[0].Title

		// steps lists each key with the focus and the match under the cursor after it.
		steps := []struct {
			// key is the key's name.
			key string
			// focused is the name or title of the match under the cursor after the key.
			focused string
			// typing is whether the input has focus after the key.
			typing bool
		}{
			{"down", artist, false},
			{"down", album, false},
			{"k", artist, false},
			{"up", artist, true},
			{"tab", artist, false},
			{"esc", artist, true},
			{"enter", artist, false},
			{"/", artist, true},
			{"down", artist, false},
		}

		for _, step := range steps {
			r.Press(step.key)
			assert.Equal(t, step.typing, typing(t, r), step.key)
			assert.Equal(t, step.focused, focused(t, r).title, step.key)
		}

		r.Send(tea.PasteMsg{Content: "x"})
		assert.Contains(t, headerRow(r), "▎/ boards▏", "a paste does not type into the results")
		assert.True(t, showing(r))
	})
}

// TestSearchScopeKeys covers [ and ] cycling the scope from the results through each source in
// display order and back to every source.
//
// The scope shows at the right of the input. A scope starts its search at once. It asks its one
// source for 50 matches of each kind, even a source that is out of search.
func TestSearchScopeKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

		searched(t, r, "boards")
		r.Press("down")

		// steps lists each key with the scope the input shows after it.
		steps := []struct {
			// scope is the scope the input shows after the key.
			scope string
			// key is the scope key.
			key string
		}{
			{"Local ▾", "]"},
			{"Jellyfin ▾", "]"},
			{"Local ▾", "["},
			{"all sources ▾", "["},
			{"Plex ▾", "["},
		}

		for _, step := range steps {
			r.Press(step.key)
			assert.Contains(t, headerRow(r), step.scope, step.key)
		}

		_, limits := fakes.searchers[plexKey].Asked()
		assert.Equal(t, []int{scopeLimit}, limits, "a scope asks a source that is out of search")

		_, limits = fakes.searchers[jellyfinKey].Asked()
		assert.Equal(t, []int{allLimit, scopeLimit, allLimit}, limits)
	})
}

// TestSearchResultsGlobalKeys covers the results keeping the global keys.
//
// Space drives the controller. ctrl+r and ctrl+s do nothing. A tab key stops the search and opens
// its tab.
//
// ctrl+r refreshing nothing shows as no page asked again of the local files. The search stopping
// shows as the Search view opening empty again. The rig holds timers, so an error toast would stay
// on the frame.
func TestSearchResultsGlobalKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModelWith(t, rig.Config{Settings: nil, Options: nil, Sources: nil, HoldTimers: true})
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

		searched(t, r, "boards")
		r.Press("down")

		pages := len(fakes.browsers[source.LocalKey].Queries)

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

		r.Press("space")
		assert.Empty(t, r.Toasts(), "the toggle fails nothing")
		assert.Nil(t, r.Update(r.Key("ctrl+r")))
		assert.Nil(t, r.Update(r.Key("ctrl+s")))
		assert.False(t, menuOpen(r))
		assert.True(t, showing(r))
		assert.Len(t, fakes.browsers[source.LocalKey].Queries, pages, "ctrl+r refreshed nothing")

		r.Press("3")

		assert.False(t, showing(r))
		assert.Contains(t, headerRow(r), "gofi › Tracks")

		r.Press("/")
		assert.Contains(t, headerRow(r), "▎/ ▏", "the search stopped")
	})
}

// TestPassesSearch covers the keys that keep their global meaning while the results have focus.
//
// They are quit and the playback keys, with the shifted arrows seeking. The plain arrows do not
// pass. A tab's number opens its tab, and any other number does nothing.
//
// A key that passes reaches the controller, or quits. The plain arrows, a and ctrl+r reach neither
// the controller nor the source. The mock with no other expectations and the pages asked of the
// local files check that.
func TestPassesSearch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

		searched(t, r, "boards")
		r.Press("down")

		pages := len(fakes.browsers[source.LocalKey].Queries)

		quit := r.Update(r.Key("q"))
		require.NotNil(t, quit, "q")
		assert.IsType(t, tea.QuitMsg{}, quit(), "q")

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()
		r.Ctrl.EXPECT().SetVolume(mock.Anything, mock.Anything).Return(nil).Once()
		r.Ctrl.EXPECT().Seek(mock.Anything, mock.Anything).Return(nil).Twice()

		r.Press("space", "n", "m", "shift+left", "shift+right")
		require.True(t, showing(r))

		r.Press("left", "right", "a", "ctrl+r")
		assert.True(t, showing(r))
		assert.Len(t, fakes.browsers[source.LocalKey].Queries, pages, "ctrl+r refreshed nothing")

		r.Press("9")
		assert.True(t, showing(r), "9 opens no tab")

		r.Press(panelview.TabQueue.Key())
		assert.False(t, showing(r))
		assert.Contains(t, headerRow(r), "gofi › Queue")
	})
}

// searchModelWith builds an 80x24 rig over the sources of the search boards.
//
// The sources show in display order. Local, Jellyfin and Navidrome are in search, and Plex is out
// of it. Each source lists 30 albums in every order a server offers. It finds nothing until a test
// sets its searcher's reply. The mouse is off, and the controller mock has no expectations. It is
// called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - cfg: the options and the timers the rig takes. Its settings and sources are the ones above.
//
// Returns:
//   - *rig.Rig: the rig.
//   - searchFakes: the sources' browsers and searchers.
func searchModelWith(t *testing.T, cfg rig.Config) (*rig.Rig, searchFakes) {
	t.Helper()

	srcs, fakes := searchSources()
	cfg.Settings, cfg.Sources = map[string]string{settings.MouseKey: "false"}, srcs

	r := rig.New(t, &cfg)
	r.Size(80, 24)

	return r, fakes
}

// searchModel builds the rig of [searchModelWith] with the options the rig gives, running every
// timer.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - searchFakes: the sources' browsers and searchers.
func searchModel(t *testing.T) (*rig.Rig, searchFakes) {
	t.Helper()

	return searchModelWith(t, rig.Config{Settings: nil, Options: nil, Sources: nil, HoldTimers: false})
}

// searchSources returns the sources of the search boards and their fakes.
//
// Local, Jellyfin and Navidrome are in search, and Plex is out of it. Each lists 30 albums and
// finds nothing.
//
// Returns:
//   - []source.Connection: the sources.
//   - searchFakes: their browsers and searchers.
func searchSources() ([]source.Connection, searchFakes) {
	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{source.LocalKey, "Local", true},
		{jellyfinKey, "Jellyfin", true},
		{navidromeKey, "Navidrome", true},
		{plexKey, "Plex", false},
	}

	fakes := searchFakes{browsers: map[string]*library.AlbumsBrowser{}, searchers: map[string]*library.Searcher{}}
	srcs := make([]source.Connection, 0, len(entries))

	for _, entry := range entries {
		browser, searcher := rig.ListingBrowser(entry.key, 30, 30), emptySearcher()

		fakes.browsers[entry.key], fakes.searchers[entry.key] = browser, searcher
		srcs = append(srcs, source.Connection{
			Player: source.Player{}, Browser: browser, Artists: nil, Tracks: nil, Lists: nil, Searcher: searcher,
			Link: nil, Art: nil, Avail: nil, Refresh: nil, Test: nil, Err: nil, Key: entry.key, Name: entry.name,
			Kind: "subsonic", Label: "Subsonic", Host: "", Sorts: catalog.AlbumSorts(), Status: source.StatusUnchecked,
			InSearch: entry.inSearch, PlaylistsOnly: false,
		})
	}

	return srcs, fakes
}

// emptySearcher returns a searcher that finds nothing until a test sets its reply.
//
// Returns:
//   - *library.Searcher: the searcher.
func emptySearcher() *library.Searcher {
	return &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
}

// typed hands the TUI the keys that type text, one rune at a time, without running their commands.
//
// It returns the command of the last key, which is the debounce of the full text.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the command of the last key.
func typed(r *rig.Rig, text string) tea.Cmd {
	var cmd tea.Cmd

	for _, each := range text {
		cmd = r.Update(r.Key(string(each)))
	}

	return cmd
}

// searched opens the Search view and types query, then lands the search the debounce of the last
// key starts.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - query: the search text.
func searched(t *testing.T, r *rig.Rig, query string) {
	t.Helper()

	r.Press("/")
	landed(t, r, typed(r, query))
}

// landed waits out a debounce and hands the TUI the message it delivers.
//
// It runs every command that message starts, such as the search and every source's answer. The
// debounce runs on the test's goroutine, where the bubble's clock moves for it. So the search lands
// in a rig that holds timers too.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - debounce: the debounce of the last key typed.
func landed(t *testing.T, r *rig.Rig, debounce tea.Cmd) {
	t.Helper()

	require.NotNil(t, debounce, "the query starts a debounce")

	msg := debounce()

	r.Run(func() tea.Msg { return msg })
}

// headerRow returns the top row of the frame as plain text.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - string: the row.
func headerRow(r *rig.Rig) string {
	return r.Lines()[0]
}

// showing reports whether the Search view shows, which the header's breadcrumb names.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether the breadcrumb names the Search view.
func showing(r *rig.Rig) bool {
	return strings.Contains(headerRow(r), searchCrumb)
}

// typing reports whether the search input has focus, which lights its caret in the accent color.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - bool: whether the caret shows in the accent color.
func typing(t *testing.T, r *rig.Rig) bool {
	t.Helper()

	lit := designtest.StyleCode(t, designtest.Palette(t).Style(theme.Accent, theme.SurfaceAlt, false))

	return designtest.StyleAt(t, r.Rows()[0], style.GlyphCaret) == lit
}

// menuOpen reports whether the source menu or the Add to playlist menu shows over the frame.
//
// The source menu lists the sources with their status marks.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether a menu shows.
func menuOpen(r *rig.Rig) bool {
	frame := r.Frame()

	return strings.Contains(frame, style.GlyphStatus+" Jellyfin") || strings.Contains(frame, "Add to playlist")
}

// focused returns the row of the Search view's results under the cursor, which shows in the
// selection colors.
//
// It returns the zero match when no row does.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - match: the row.
func focused(t *testing.T, r *rig.Rig) match {
	t.Helper()

	selected := designtest.SGR(designtest.Palette(t).CursorBold)
	col, top := r.Cell(searchPanel)
	first := col + titleInset
	lines, rows := r.Lines(), r.Rows()

	var found match

	for row := top + 1; row < len(lines); row++ {
		cells := []rune(lines[row])
		if len(cells) <= first || string(cells[col]) != "│" {
			break
		}

		text, _, _ := strings.Cut(string(cells[first:]), "  ")

		switch {
		case strings.Contains(text, " ─"):
			found.group = groupName(text)
		case isLabel(text):
			found.label, _, _ = strings.Cut(text, " ")
		case designtest.CellStyle(t, rows[row], first) == selected:
			found.title = text

			return found
		default:
			// A row away from the cursor.
		}
	}

	return match{}
}

// groupName returns the name of the source a group's header names, before its count and rule.
//
// Parameters:
//   - header: the header's text from its first cell.
//
// Returns:
//   - string: the source's name.
func groupName(header string) string {
	name, _, _ := strings.Cut(header, " ─")
	fields := strings.Fields(name)

	if len(fields) > 1 && strings.IndexFunc(fields[len(fields)-1], unicode.IsLetter) < 0 {
		fields = fields[:len(fields)-1]
	}

	return strings.Join(fields, " ")
}

// isLabel reports whether a row's text is the label of a kind of match, such as ARTISTS 1.
//
// Parameters:
//   - text: the row's text from its first cell.
//
// Returns:
//   - bool: whether the text is an upper case word and a count.
func isLabel(text string) bool {
	word, count, ok := strings.Cut(text, " ")

	return ok && word != "" && word == strings.ToUpper(word) && strings.IndexFunc(word, unicode.IsLetter) == 0 &&
		strings.IndexFunc(count, unicode.IsLetter) < 0
}

// statusOf returns the status the sidebar shows for a source that is not the active one, by its
// mark and the mark's color.
//
// The sidebar shows at 120 columns and up.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
//
// Returns:
//   - source.Status: the status.
func statusOf(t *testing.T, r *rig.Rig, name string) source.Status {
	t.Helper()

	pal := designtest.Palette(t)
	_, top := r.Cell(sidebarPanel)
	lines, rows := r.Lines(), r.Rows()
	width := strings.Index(lines[top], "╮")
	require.Positive(t, width, "the sidebar shows")

	for row := top + 1; row < len(lines); row++ {
		side := lines[row][:width]

		at := strings.Index(side, " "+name+" ")
		if at < 0 {
			continue
		}

		col := canvas.Width(side[:at]) - 1
		mark := string([]rune(lines[row])[col])

		for _, status := range []source.Status{
			source.StatusConnected, source.StatusSignIn, source.StatusOffline, source.StatusUnchecked,
		} {
			badge := sourcecard.Listed(status)
			paint := designtest.SGR(pal.Style(badge.Tone, theme.Surface, false))

			if mark == badge.Mark && designtest.CellStyle(t, rows[row], col) == paint {
				return status
			}
		}

		require.Failf(t, "no status", "the sidebar marks %s with %q in no status's color", name, mark)
	}

	require.Failf(t, "no source", "the sidebar shows no %s", name)

	return source.StatusUnchecked
}

// playlistsRig builds a 120x36 rig over the board's local albums and more sources, with gofi's own
// playlists from own and the kinds of source the drivers declare.
//
// The local files are active and connected, with their first page landed. They search through a
// searcher that finds nothing. The rig holds timers, so a toast stays on the frame. It is called
// inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - own: gofi's own playlists, or nil for none.
//   - more: the sources after the local files.
//
// Returns:
//   - *rig.Rig: the rig.
func playlistsRig(t *testing.T, own *playlists.Library, more ...source.Connection) *rig.Rig {
	t.Helper()

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	srcs := slices.Concat([]source.Connection{localFiles(files)}, more)
	r := rig.New(t, &rig.Config{
		Settings:   map[string]string{settings.MouseKey: "false"},
		Options:    func(opts *assembly.Options) { opts.Playlists = own },
		Sources:    srcs,
		HoldTimers: true,
		SignIn:     &accounts.Accounts{},
	})
	r.Size(120, 36)

	return r
}

// localFiles returns the local files over a browser.
//
// The source is connected and in search. Its searcher finds nothing.
//
// Parameters:
//   - files: the browser.
//
// Returns:
//   - source.Connection: the source.
func localFiles(files *library.AlbumsBrowser) source.Connection {
	return source.Connection{
		Player: source.Player{}, Browser: files, Artists: nil, Tracks: nil, Lists: nil, Searcher: emptySearcher(),
		Link: nil, Art: nil, Avail: nil, Refresh: nil, Test: nil, Err: nil, Key: source.LocalKey, Name: "Local",
		Kind: source.LocalKey, Label: "", Host: "", Sorts: nil, Status: source.StatusConnected, InSearch: true,
		PlaylistsOnly: false,
	}
}
