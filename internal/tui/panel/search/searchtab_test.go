// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// youtubeKey is the key of the YouTube source of the playlists tests.
const youtubeKey = accountstest.YouTubeKey

// TestSearchOpenAndClose covers / opening the Search view over the open tab with the input in focus
// and no tab highlighted.
//
// Esc closes it back to that tab and stops the search. The view then opens empty the next time.
func TestSearchOpenAndClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := searchModel(t)
		selected := designtest.SGR(designtest.Palette(t).CursorBold)

		r.Press("3")
		require.Contains(t, r.Rows()[1], selected, "the Tracks tab is highlighted")

		r.Press("/")

		require.True(t, showing(r))
		assert.True(t, typing(r))
		assert.NotContains(t, r.Rows()[1], selected, "no tab is highlighted")
		assert.Contains(t, headerRow(r), "gofi › Search     ▎/ ▏")
		assert.Contains(t, headerRow(r), "all sources ▾")

		r.Type("boards")
		require.Contains(t, headerRow(r), "▎/ boards▏")

		r.Press("esc")

		assert.False(t, showing(r))
		assert.Contains(t, headerRow(r), "gofi › Tracks", "the tab stays for esc to go back to")

		r.Press("/")
		assert.Contains(t, headerRow(r), "▎/ ▏", "esc stops the search, so the view opens empty")
	})
}

// TestSearchCompactOnly covers the mini layout, which has no Search view.
//
// The / key does nothing in the mini layout, and a resize from the compact layout to the mini one
// stops the search. The mini layout shows no header, so what / did there shows once the window is
// compact again.
func TestSearchCompactOnly(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := searchModel(t)

		r.Size(37, 12)
		r.Press("/")
		r.Size(80, 24)
		assert.False(t, showing(r))

		r.Press("/")
		r.Type("boards")
		r.Size(37, 12)
		r.Size(80, 24)

		assert.False(t, showing(r))

		r.Press("/")
		assert.Contains(t, headerRow(r), "▎/ ▏", "leaving the compact layout stops the search")
	})
}

// TestModelSearchDebounce covers typing through to results.
//
// Each key restarts the debounce. The last query alone is asked of each source in search, once, for
// 10 matches of each kind. The answers stream into their groups and set each source's status.
//
// The statuses show in the sidebar at 120 columns, each but the active source's. The local files'
// status shows once the Albums view lists another source.
func TestModelSearchDebounce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(18*time.Millisecond, library.SearchResults(), nil)
		fakes.searchers[jellyfinKey].Reply = library.AnswerWith(30*time.Millisecond, catalog.Results{}, library.ErrHTTP500)
		fakes.searchers[navidromeKey].Reply = library.AnswerWith(41*time.Millisecond, library.NavidromeSearchResults(), nil)

		r.Press("/")

		replaced := designtest.Started(r.Type("bo"))

		time.Sleep(100 * time.Millisecond)

		last := designtest.Started(r.Type("ards"))

		r.Run(replaced)

		for key, searcher := range fakes.searchers {
			queries, _ := searcher.Asked()
			assert.Empty(t, queries, "%s is asked nothing before the debounce of the last key ends", key)
		}

		r.Run(last)

		// Each source in search is asked once, with the last query.
		for _, key := range []string{source.LocalKey, jellyfinKey, navidromeKey} {
			queries, limits := fakes.searchers[key].Asked()
			assert.Equal(t, []string{"boards"}, queries, key)
			assert.Equal(t, []int{allLimit}, limits, key)
		}

		queries, _ := fakes.searchers[plexKey].Asked()
		assert.Empty(t, queries, "Plex is not in search")

		frame := r.Frame()
		assert.Contains(t, frame, "Search 47 results · 3 of 3 sources")
		assert.Contains(t, frame, "error: HTTP 500")
		assert.Contains(t, frame, "not in search")

		r.Size(120, 36)
		assert.Equal(t, source.StatusOffline, statusOf(t, r, "Jellyfin"))
		assert.Equal(t, source.StatusConnected, statusOf(t, r, "Navidrome"))
		assert.Equal(t, source.StatusUnchecked, statusOf(t, r, "Plex"))

		r.Press("esc", "]")
		assert.Equal(t, source.StatusConnected, statusOf(t, r, "Local"))
	})
}

// TestSearchSeeAll covers the see all key.
//
// In a search of every source, the right arrow scopes the search to the source of the group under
// the cursor. That search requests 50 matches of each kind from the source. The left arrow goes
// back to every source, and each arrow does nothing where it does not apply.
func TestSearchSeeAll(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[navidromeKey].Reply = library.AnswerWith(0, library.NavidromeSearchResults(), nil)

		searched(t, r, "boards")
		r.Press("down")

		assert.Nil(t, r.Update(r.Key("left")), "every source is in scope already")

		r.Press("right")

		assert.Contains(t, headerRow(r), "Navidrome ▾")

		_, limits := fakes.searchers[navidromeKey].Asked()
		assert.Equal(t, []int{allLimit, scopeLimit}, limits)

		assert.Nil(t, r.Update(r.Key("right")), "one source is in scope already")

		r.Press("left")

		assert.Contains(t, headerRow(r), "all sources ▾")
	})
}

// TestSearchPlayAndAdd covers enter and a on the results.
//
// A track plays on its own or joins the queue through the controller. An album first loads its
// tracks from its own source, which need not be the active one. An artist adds nothing, and the
// active source and the Search view stay.
//
// Each play and add ends with no error toast, which the rig would leave on the frame. The active
// source shows on the Albums view once the Search view closes.
func TestSearchPlayAndAdd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModelWith(t, rig.Config{Settings: nil, Options: nil, Sources: nil, HoldTimers: true})

		// Local finds two tracks only, so every kind of Navidrome's matches fits the panel.
		found := catalog.Results{Artists: nil, Albums: nil, Tracks: library.SearchResults().Tracks[:2]}
		fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, found, nil)
		fakes.searchers[navidromeKey].Reply = library.AnswerWith(0, library.NavidromeSearchResults(), nil)

		navidrome := fakes.browsers[navidromeKey]
		navidrome.Tracks = library.NavidromeSearchResults().Tracks

		searched(t, r, "boards")
		r.Press("down")

		track := []queue.Item{queue.ItemOf(library.SearchResults().Tracks[0])}
		album := queue.Of(navidrome.Tracks)

		mock.InOrder(
			r.Ctrl.EXPECT().Play(mock.Anything, track, 0).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, track).Return(nil).Once(),
			r.Ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
		)

		on := focused(t, r)
		require.Equal(t, match{title: found.Tracks[0].Title, label: "TRACKS", group: "Local"}, on)

		r.Press("enter")
		assert.Empty(t, r.Toasts(), "the play of the track fails nothing")

		r.Press("a")
		assert.Empty(t, r.Toasts(), "the add of the track fails nothing")

		r.Press("tab")

		on = focused(t, r)
		assert.Equal(t, "ARTISTS", on.label)
		assert.Equal(t, "Navidrome", on.group, "tab goes to the next group")

		r.Press("down")

		picked := library.NavidromeSearchResults().Albums[0]
		require.Equal(t, match{title: picked.Title, label: "ALBUMS", group: "Navidrome"}, focused(t, r))
		require.Equal(t, "al-1", picked.Ref)

		r.Press("enter")
		assert.Empty(t, r.Toasts(), "the play of the album fails nothing")

		r.Press("a")
		assert.Empty(t, r.Toasts(), "the add of the album fails nothing")
		assert.Equal(t, []string{"al-1", "al-1"}, navidrome.Refs)
		assert.Empty(t, fakes.browsers[source.LocalKey].Refs)

		r.Press("up")
		assert.Nil(t, r.Update(r.Key("a")), "an artist adds nothing")
		assert.True(t, showing(r))

		r.Press("esc", "esc")
		assert.Contains(t, r.Lines()[2], "Local ▾", "the local files stay active")
	})
}

// TestSearchPlaylists covers a YouTube group in a search of every source.
//
// Its tracks show as VIDEOS with their channels, and its playlists as PLAYLISTS with their owners
// and video counts. Enter and a on a playlist load its videos from its own source, which need not
// be the active one, and play them or add them to the queue.
//
// Each play and add ends with no error toast, which the rig would leave on the frame.
func TestSearchPlaylists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newPlaylistLister()
		found := library.YouTubeSearchResults()

		youtube := emptySearcher()
		youtube.Reply = library.AnswerWith(0, found, nil)

		r := playlistsRig(t, nil, youtubeLister(youtube, lister))

		searched(t, r, "teardrop")
		r.Press("down")

		frame := r.Frame()
		assert.Contains(t, frame, "YouTube 20")
		assert.Contains(t, frame, "VIDEOS 10")
		assert.Contains(t, frame, "Massive Attack - Topic")
		assert.Contains(t, frame, "PLAYLISTS 10")
		assert.Contains(t, frame, "Chill Nation · 50 videos")
		assert.NotContains(t, frame, "Trip Hop Essentials", "a search of every source shows five playlists")

		items := playlistItems(lister.Tracks, catalog.Origin{Source: youtubeKey, Ref: found.Playlists[2].Ref})

		mock.InOrder(
			r.Ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
		)

		// The playlists follow the videos, and the third is Songs Like Teardrop.
		for focused(t, r).label == "VIDEOS" {
			r.Press("down")
		}

		r.Press("down", "down")
		require.Equal(t, match{title: found.Playlists[2].Title, label: "PLAYLISTS", group: "YouTube"}, focused(t, r))

		r.Press("enter")
		assert.Empty(t, r.Toasts(), "the play of the playlist fails nothing")

		r.Press("a")
		assert.Empty(t, r.Toasts(), "the add of the playlist fails nothing")
		assert.Equal(t, []string{found.Playlists[2].Ref, found.Playlists[2].Ref}, lister.Asked)
	})
}

// TestSearchContext covers the ways to choose from the context menu of a track found:
//   - a click on Play and on Add to queue.
//   - the arrows and enter, which move the menu's cursor and leave the results' cursor in place.
//   - the menu key opening the menu on the track under the cursor.
//   - a middle click, which adds the track with no menu.
func TestSearchContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := searchRig(t)

		found := library.NavidromeSearchResults().Tracks[0]
		track := []queue.Item{queue.ItemOf(found)}
		_, tracks := cellFrom(t, r, "TRACKS", 0)
		col, row := cellFrom(t, r, found.Title, tracks)

		r.RightClick(col, row)

		// Play is the entry above Play next.
		at, next := cellFrom(t, r, "Play next", 0)

		r.Ctrl.EXPECT().Play(mock.Anything, track, 0).Return(nil).Once()
		r.Click(at, next-1)
		assert.NotContains(t, r.Frame(), "Play next", "the choice closes the menu")

		r.Ctrl.EXPECT().Add(mock.Anything, track).Return(nil).Times(3)
		r.RightClick(col, row)
		r.Click(cellFrom(t, r, "Add to queue", 0))

		r.Press(keymap.ContextMenu)
		require.Contains(t, r.Frame(), "─ "+found.Title+" ─")

		r.Press(keymap.Down, keymap.Down, keymap.Enter)
		assert.NotContains(t, r.Frame(), "Play next")
		assert.Equal(t, found.Title, focused(t, r).title)

		r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseMiddle, Mod: 0})
		assert.NotContains(t, r.Frame(), "Play next")
	})
}

// TestSearchCollectionContext covers the context menus of the results that are no track. Play plays
// a playlist found with its videos, and Open opens the albums of an artist found.
func TestSearchCollectionContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newPlaylistLister()
		found := library.YouTubeSearchResults()

		youtube := emptySearcher()
		youtube.Reply = library.AnswerWith(0, found, nil)

		r := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.MouseKey: "true"}, Options: nil,
			Sources: []source.Connection{youtubeLister(youtube, lister)}, SignIn: &accountstest.Accounts{},
		})
		r.Size(120, 36)
		searched(t, r, "teardrop")
		r.Press(keymap.Down)

		for focused(t, r).label != "PLAYLISTS" {
			r.Press(keymap.Down)
		}

		items := playlistItems(lister.Tracks, catalog.Origin{Source: youtubeKey, Ref: found.Playlists[0].Ref})

		r.Ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()
		r.Press(keymap.ContextMenu)
		require.Contains(t, r.Frame(), "─ "+found.Playlists[0].Title+" ─")
		r.Press(keymap.Enter)

		artists, _ := searchRig(t)
		name := library.NavidromeSearchResults().Artists[0].Name
		_, label := cellFrom(t, artists, "ARTISTS", 0)

		artists.RightClick(cellFrom(t, artists, name, label))
		artists.Click(cellFrom(t, artists, "Open ", 0))
		assert.Contains(t, headerRow(artists), "gofi › Albums › "+name)
	})
}

// TestSearchMenuKey covers the menu key on a search result while gofi leaves the mouse to the terminal. It opens the
// menu of the result under the cursor and leaves the cursor there.
func TestSearchMenuKey(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[navidromeKey].Reply = library.AnswerWith(0, library.NavidromeSearchResults(), nil)

		searched(t, r, "boards")
		r.Press(keymap.Down)

		title := focused(t, r).title
		require.NotEmpty(t, title)

		r.Press(keymap.ContextMenu)
		assert.Contains(t, r.Frame(), "─ "+title+" ─")
		assert.Equal(t, title, focused(t, r).title, "the cursor stays on the result")
	})
}

// TestSearchPlayingContext covers the context menu of what plays over a search, whether the input
// or the results have the focus. Next plays the next track and types nothing. Open Now playing and
// Open Queue close the search and open their view.
func TestSearchPlayingContext(t *testing.T) {
	t.Parallel()

	// tests lists each entry with the place it leaves the breadcrumb at.
	tests := []struct{ entry, place string }{
		{"Next ", "gofi › Search"}, {"Open Now playing", "gofi › Now playing"}, {"Open Queue", "gofi › Queue"},
	}

	// focuses maps the part of the view with the focus to the keys that give it the focus.
	focuses := map[string][]string{"input": nil, "results": {keymap.Down}}

	for _, tt := range tests {
		for focus, keys := range focuses {
			t.Run(strings.TrimSpace(tt.entry)+" from the "+focus, func(t *testing.T) {
				t.Parallel()

				synctest.Test(t, func(t *testing.T) {
					r, _ := searchRig(t)
					r.Size(120, 36)
					r.Send(live.StateMsg(designtest.State()))
					r.Press(keys...)

					if tt.entry == "Next " {
						r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()
					}

					r.RightClick(cellFrom(t, r, "Dissolved Girl", 0))
					r.Click(cellFrom(t, r, tt.entry, 0))
					assert.Contains(t, headerRow(r), tt.place)

					if tt.entry == "Next " {
						assert.Contains(t, headerRow(r), "/ boards")
						assert.NotContains(t, headerRow(r), "boardsn")
					}
				})
			})
		}
	}
}

// TestSearchSignInStays covers a source whose search tells that the account has to sign in again. A playlist
// opened before then opens again from memory, which leaves the source asking to sign in. The next failed
// search does not warn a second time.
func TestSearchSignInStays(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister, youtube := newPlaylistLister(), emptySearcher()
		conn := youtubeLister(youtube, lister)
		r := playlistsRig(t, nil, cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultRows))

		r.Press(panelview.TabPlaylists.Key(), "enter", "esc")
		require.Equal(t, []string{lister.Listing[0].Ref}, lister.Asked)

		youtube.Reply = library.AnswerWith(0, catalog.Results{}, source.ErrSignIn)

		searched(t, r, "teardrop")
		require.Len(t, r.Toasts(), 1)
		require.Equal(t, toast.SignInTitle("YouTube"), r.Toasts()[0].Title)

		r.Press("esc", "esc", "esc")
		require.Empty(t, r.Toasts())
		require.False(t, showing(r))

		r.Press("enter")
		require.Contains(t, r.Frame(), lister.Tracks[0].Title)
		require.Len(t, lister.Asked, 1, "the playlist opens from memory")

		searched(t, r, "teardrop")
		assert.Empty(t, r.Toasts(), "the source still asks to sign in")
	})
}

// TestSearchZones covers the mouse on the Search view's results.
//
// A click moves the focus to the results and selects a row, a double-click on a track plays it, and
// the wheel scrolls them and leaves the cursor on its row.
func TestSearchZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := searchRig(t)
		require.True(t, typing(r))

		col, row := cellFrom(t, r, "Geogaddi", 2)
		r.ClickAlone(col, row)
		assert.False(t, typing(r), "the click moves the focus to the results")
		assert.Equal(t, "Geogaddi", focused(t, r).title)

		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Equal(t, "Geogaddi", focused(t, r).title)

		r.Ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) == 1 && items[0].Title == "Dawn Chorus"
		}), 0).Return(nil).Once()

		col, row = cellFrom(t, r, "Dawn Chorus", 2)
		r.DoubleClick(col, row)
		assert.Equal(t, "Dawn Chorus", focused(t, r).title)
	})
}

// TestSearchGroupZones covers a click on a group's header.
//
// The click searches the group's source alone. A click on the header while one source is searched
// searches every source again.
func TestSearchGroupZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchRig(t)

		col, row := cellFrom(t, r, "Navidrome 4", 2)
		r.ClickAlone(col, row)
		assert.Contains(t, headerRow(r), "Navidrome ▾")

		_, limits := fakes.searchers[navidromeKey].Asked()
		assert.Equal(t, []int{allLimit, scopeLimit}, limits)

		col, row = cellFrom(t, r, "Navidrome 4", 2)
		r.ClickAlone(col, row)
		assert.Contains(t, headerRow(r), "all sources ▾")
	})
}

// searchRig builds an 80x24 rig over the sources of the search boards with the mouse on and the
// search for "boards" landed.
//
// Navidrome finds an artist, an album, and two tracks. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - searchFakes: the sources' browsers and searchers.
func searchRig(t *testing.T) (*rig.Rig, searchFakes) {
	t.Helper()

	srcs, fakes := searchSources()
	fakes.searchers[navidromeKey].Reply = library.AnswerWith(0, library.NavidromeSearchResults(), nil)

	r := rig.New(t, &rig.Config{Settings: map[string]string{settings.MouseKey: "true"}, Options: nil, Sources: srcs})
	r.Size(80, 24)

	searched(t, r, "boards")

	return r, fakes
}

// cellFrom returns where text first shows on the frame, reading the rows down from a row, and
// fails the test when it does not show.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - text: the text.
//   - from: the first row to read.
//
// Returns:
//   - col: the column of the text's first cell.
//   - row: its row.
func cellFrom(t *testing.T, r *rig.Rig, text string, from int) (col, row int) {
	t.Helper()

	lines := r.Lines()

	for row = from; row < len(lines); row++ {
		if before, _, ok := strings.Cut(lines[row], text); ok {
			return canvas.Width(before), row
		}
	}

	require.Failf(t, "text not on the frame", "%q from row %d in\n%s", text, from, r.Frame())

	return 0, 0
}

// newPlaylistLister returns a source's playlists of the first three of the YouTube board's
// playlists, each with Liked Music's first twenty videos.
//
// Returns:
//   - *playliststest.PlaylistLister: the playlists.
func newPlaylistLister() *playliststest.PlaylistLister {
	return &playliststest.PlaylistLister{
		Listing: playliststest.YouTubePlaylistRows()[:3], Tracks: playliststest.LikedTracks()[:20],
	}
}

// youtubeLister returns the YouTube source of the playlists tests, which lists no albums and lists
// playlists alone through lister.
//
// Parameters:
//   - searcher: the source's searcher.
//   - lister: the source's playlists.
//
// Returns:
//   - source.Connection: the source.
func youtubeLister(searcher *library.Searcher, lister *playliststest.PlaylistLister) source.Connection {
	return source.Connection{
		Player: source.Player{}, Browser: rig.ListingBrowser(youtubeKey, 0, 0), Artists: nil, Tracks: nil,
		Lists: lister, Editor: nil, Searcher: searcher, Link: nil, Art: nil, Avail: nil, Refresh: nil, Mirror: nil, Test: nil, Err: nil,
		Key: youtubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Host: "",
		Sorts: []catalog.AlbumSort{catalog.SortAdded}, Status: source.StatusUnchecked, InSearch: true,
		PlaylistsOnly: true,
	}
}

// ownStore returns a database of the test's own, closed as the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func ownStore(t *testing.T) *store.Store {
	t.Helper()

	db := storetest.Open(t)

	return db
}

// playlistItems returns the queue items that play a playlist's tracks, each with the playlist as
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
