// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestTrackKeys covers the list keys moving the cursor within the listing. The background fill has
// loaded each page once, so the keys ask for none. The source keys leave the listing as it is.
func TestTrackKeys(t *testing.T) {
	t.Parallel()

	// tests lists the keys pressed in order, the cursor they leave and whether the last was
	// handled.
	tests := []struct {
		name    string
		keys    []string
		cursor  int
		handled bool
	}{
		{name: "down", keys: []string{"j", "down"}, cursor: 2, handled: true},
		{name: "up at the top", keys: []string{"k", "up"}, cursor: 0, handled: true},
		{name: "page down", keys: []string{"pgdown", "pgdown"}, cursor: 50, handled: true},
		{name: "page up", keys: []string{"pgdown", "pgup"}, cursor: 0, handled: true},
		{name: "bottom", keys: []string{"G"}, cursor: 249, handled: true},
		{name: "top", keys: []string{"end", "g"}, cursor: 0, handled: true},
		{name: "home", keys: []string{"G", "home"}, cursor: 0, handled: true},
		{name: "source menu", keys: []string{keymap.SourceMenu}, cursor: 0, handled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state, browser, _ := shownTracks(t, 250, 250)

			var handled bool

			for _, key := range tt.keys {
				var cmd tea.Cmd

				cmd, handled = press(state, key)
				landTrackPages(t, state, cmd)
			}

			assert.Equal(t, tt.handled, handled)
			assert.Equal(t, tt.cursor, state.list.Cursor())
			assert.Equal(t, []int{0, 100, 200}, browser.Offsets(), "each page once")
		})
	}
}

// TestTrackBottomUnknownTotal covers G on a listing whose source reports no total: the cursor
// goes to the last loaded track, and the pages after it load.
func TestTrackBottomUnknownTotal(t *testing.T) {
	t.Parallel()

	state, browser, _ := shownTracks(t, 250, catalog.TotalUnknown)

	cmd, handled := press(state, "G")
	require.True(t, handled)
	landTrackPages(t, state, cmd)

	assert.Equal(t, catalog.DefaultPageSize-1, state.list.Cursor())
	assert.Equal(t, []int{0, 100}, browser.Offsets())
	assert.Equal(t, "200+", state.list.Count())
}

// TestTrackPlay covers enter queuing the track under the cursor and the loaded tracks after
// it, and playing the first. It queues as many as a page holds, up to the first track still
// loading, as while the background fill has loaded only the first page.
func TestTrackPlay(t *testing.T) {
	t.Parallel()

	// tests lists the keys that place the cursor, whether only the first page has loaded, and the
	// rows enter should queue.
	tests := []struct {
		name        string
		keys        []string
		first, last int
		firstPage   bool
	}{
		{name: "to the first gap", keys: []string{"j", "j", "j"}, first: 3, last: 99, firstPage: true},
		{name: "a page", keys: []string{"j", "j", "j"}, first: 3, last: 102},
		{name: "a page further down", keys: []string{"pgdown", "pgdown"}, first: 50, last: 149},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			browser := listingTracks(t, source.LocalKey, 250, 250)
			state, _, ctrl := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser))

			if tt.firstPage {
				msg, ok := openActive(state)().(pageMsg)
				require.True(t, ok, "the first page alone")
				require.NotNil(t, state.land(&msg), "the fill's next page stays on its way")
			} else {
				landTrackPages(t, state, openActive(state))
			}

			for _, key := range tt.keys {
				cmd, _ := press(state, key)
				landTrackPages(t, state, cmd)
			}

			items := make([]queue.Item, 0, tt.last-tt.first+1)
			for _, track := range browser.Listing[tt.first : tt.last+1] {
				items = append(items, queue.ItemOf(track))
			}

			ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()

			cmd, handled := press(state, keymap.Enter)
			require.True(t, handled)
			require.NotNil(t, cmd)
			assert.Nil(t, cmd())
		})
	}
}

// TestTrackAdd covers a appending the track under the cursor to the queue.
func TestTrackAdd(t *testing.T) {
	t.Parallel()

	state, browser, ctrl := shownTracks(t, 250, 250)

	cmd, _ := press(state, "j")
	require.Nil(t, cmd)

	ctrl.EXPECT().Add(mock.Anything, []queue.Item{queue.ItemOf(browser.Listing[1])}).Return(nil).Once()

	cmd, handled := press(state, "a")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
}

// TestTrackSelect covers the keys that pick tracks and what acts on the tracks picked:
//   - t picks the track under the cursor, and shift and down pick on from it.
//   - enter plays the tracks picked alone, a adds them and Play next queues them next.
//   - esc drops them and is taken, and with none picked it is left to the TUI.
func TestTrackSelect(t *testing.T) {
	t.Parallel()

	state, browser, ctrl := shownTracks(t, 250, 250)

	for _, key := range []string{"j", keymap.Select, keymap.SelectDown, keymap.SelectDown} {
		cmd, handled := press(state, key)
		require.True(t, handled, key)
		landTrackPages(t, state, cmd)
	}

	items := []queue.Item{
		queue.ItemOf(browser.Listing[1]), queue.ItemOf(browser.Listing[2]), queue.ItemOf(browser.Listing[3]),
	}

	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
	ctrl.EXPECT().PlayNext(mock.Anything, items).Return(nil).Once()

	for _, key := range []string{keymap.Enter, keymap.Add} {
		cmd, handled := press(state, key)
		require.True(t, handled)
		require.NotNil(t, cmd)
		assert.Nil(t, cmd())
	}

	cmd, ok := state.Update(view.PlayNextMsg{})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	assert.Len(t, state.Picked(), 3)

	cmd, handled := press(state, keymap.Esc)
	assert.True(t, handled)
	assert.Nil(t, cmd)
	assert.Nil(t, state.Picked())

	_, handled = press(state, keymap.Esc)
	assert.False(t, handled, "with nothing picked esc is the TUI's")
}

// TestTrackCommandFails covers a refused play or add coming back as a failMsg that wraps the
// controller's error.
func TestTrackCommandFails(t *testing.T) {
	t.Parallel()

	state, _, ctrl := shownTracks(t, 250, 250)

	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(playback.ErrClosed).Once()
	ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(playback.ErrClosed).Once()

	for _, key := range []string{keymap.Enter, "a"} {
		cmd, handled := press(state, key)
		require.True(t, handled)
		require.NotNil(t, cmd)

		msg, ok := cmd().(failMsg)
		require.True(t, ok, "%s reports its failure", key)
		require.ErrorIs(t, msg.err, playback.ErrClosed)
	}
}

// TestTrackNothingToPlay covers enter and a doing nothing while still taking the key. That
// holds on a row still loading and on a source that lists no tracks.
func TestTrackNothingToPlay(t *testing.T) {
	t.Parallel()

	loading, _, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, listingTracks(t, source.LocalKey, 250, 250)))
	require.NotNil(t, openActive(loading), "the first page is in flight")

	unlisted, _, _ := newTestTracks(t, boardRows, trackSource(designtest.ServerKey, serverName, sourcemocks.NewMockBrowser(t)))
	require.Nil(t, openActive(unlisted))

	for _, view := range []*State{loading, unlisted} {
		for _, key := range []string{keymap.Enter, "a"} {
			cmd, handled := press(view, key)
			assert.True(t, handled)
			assert.Nil(t, cmd)
		}
	}
}

// TestTrackKeyFollowsSource covers a key press after the source changed without the view being
// opened again. The source keys ask the TUI for another source and leave the listing as it is.
// Enter lists the new source and asks for its first page without playing, which the player mock
// would reject.
func TestTrackKeyFollowsSource(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 250, 250)
	other := listingTracks(t, designtest.ServerKey, 10, 10)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser), trackSource(designtest.ServerKey, serverName, other))

	landTrackPages(t, state, openActive(state))
	require.True(t, lineup.next())

	for key, step := range map[string]int{"[": -1, "]": 1} {
		cmd, handled := press(state, key)
		require.True(t, handled)
		require.NotNil(t, cmd)
		assert.Equal(t, view.ActivateSourceMsg{Key: "", Step: step}, cmd())
	}

	assert.Equal(t, localName, state.source, "the TUI makes the other source active")

	cmd, handled := press(state, keymap.Enter)

	require.True(t, handled)
	landTrackPages(t, state, cmd)

	assert.Equal(t, serverName, state.source)
	assert.Equal(t, []int{0}, other.Offsets())
	assert.Equal(t, "Track 0", firstTrackRow(t, state))
}

// twoSources returns an open Tracks view over the local files and the Navidrome server, with the
// local files active and their tracks landed.
func twoSources(t *testing.T) *State {
	t.Helper()

	files := listingTracks(t, source.LocalKey, 3, 3)
	server := listingTracks(t, designtest.ServerKey, 2, 2)
	state, _, _ := newTestTracks(t, boardRows,
		trackSource(source.LocalKey, localName, files), trackSource(designtest.ServerKey, serverName, server))

	landTrackPages(t, state, openActive(state))

	return state
}

// drawn returns the Tracks panel drawn at 120x36.
func drawn(t *testing.T, state *State) *canvas.Canvas {
	t.Helper()

	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: boardHeight}

	return tracksCanvas(t, area, &playback.State{}, state)
}

// TestTrackPickers covers the Tracks view's pickers. ctrl+s opens the source menu, which takes
// every key but the quit keys while it shows and asks the TUI for the source chosen. The panel
// shows it under the source picker. The listing keeps its cursor meanwhile.
func TestTrackPickers(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	cmd, took := press(state, keymap.SourceMenu)
	require.True(t, took)
	require.Nil(t, cmd)
	require.True(t, state.Menu())

	cv := drawn(t, state)
	assert.Contains(t, cv.Plain(), "● "+serverName)
	assert.Contains(t, strings.Split(cv.Plain(), "\n")[0], "source "+localName+" ▾")

	entry, marked := designtest.ZoneAt(t, cv, "● "+serverName)
	require.True(t, marked, "the server's entry is a zone")

	_, took = press(state, keymap.Add)
	assert.True(t, took, "the menu takes the view's keys")

	_, took = press(state, keymap.Close)
	assert.False(t, took, "the quit keys are the TUI's")

	_, _ = press(state, keymap.Down)

	cmd, _ = press(state, keymap.Enter)
	require.NotNil(t, cmd)
	assert.Equal(t, view.ActivateSourceMsg{Key: designtest.ServerKey, Step: 0}, cmd())
	assert.False(t, state.Menu())
	assert.Equal(t, 0, state.list.Cursor())

	_, _ = press(state, keymap.SourceMenu)
	cmd, took = state.Click(entry)
	require.True(t, took)
	require.NotNil(t, cmd)
	assert.Equal(t, view.ActivateSourceMsg{Key: designtest.ServerKey, Step: 0}, cmd(), "a click on the entry chooses it")
}

// TestTrackSorts covers the Tracks view's sort menu, which offers the one order and Favorites only
// while gofi keeps favorites. Its picker takes clicks then, and Favorites only lists the favorite
// tracks alone. Without favorites the menu stays closed and its picker takes no click.
func TestTrackSorts(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	_, took := press(state, keymap.SortMenu)
	assert.True(t, took)
	assert.False(t, state.Menu(), "gofi keeps no favorites")

	_, marked := designtest.ZoneAt(t, drawn(t, state), "Artist ▾")
	assert.False(t, marked, "the sort picker takes no click")

	liked := listingTracks(t, source.LocalKey, 1, 1)
	state.rt.Favorites = liked

	picker, marked := designtest.ZoneAt(t, drawn(t, state), "Artist ▾")
	require.True(t, marked, "the sort picker takes clicks")

	_, took = state.Click(picker)
	require.True(t, took)
	require.True(t, state.Menu())

	plain := drawn(t, state).Plain()
	assert.Contains(t, plain, "│ "+caption.FavoritesOnly+" │")
	assert.Contains(t, plain, "│────")

	_, _ = press(state, keymap.Down)

	cmd, _ := press(state, keymap.Enter)
	landTrackPages(t, state, cmd)
	assert.True(t, state.favorites)
	assert.Equal(t, []int{0}, liked.Offsets())
	assert.Equal(t, caption.FavoritesOnly, state.sortText())

	_, _ = press(state, keymap.SortMenu)
	_, _ = press(state, keymap.Up)

	cmd, _ = press(state, keymap.Enter)
	landTrackPages(t, state, cmd)
	assert.False(t, state.favorites)
}

// TestTrackMenuCloses covers what closes an open menu beside its keys: a click elsewhere, which
// does nothing else, opening the view again, and a panel with no room, as in a layout without the
// main panel. The wheel elsewhere does nothing while it shows.
func TestTrackMenuCloses(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	picker, marked := designtest.ZoneAt(t, drawn(t, state), localName+" ▾")
	require.True(t, marked, "the source picker takes clicks")

	_, _ = state.Click(picker)
	require.True(t, state.Menu())

	_, took := state.Scroll(rowZone{Index: 1}, keymap.Down)
	assert.True(t, took)
	assert.Equal(t, 0, state.list.Cursor(), "the wheel outside the menu does nothing")

	_, took = state.Click(rowZone{Index: 2})
	assert.True(t, took)
	assert.False(t, state.Menu())
	assert.Equal(t, 0, state.list.Cursor(), "the click only closes the menu")

	_, _ = press(state, keymap.SourceMenu)
	assert.Nil(t, state.Open())
	assert.False(t, state.Menu())

	_, _ = press(state, keymap.SourceMenu)
	assert.Nil(t, state.Resize(layout.Rect{}))
	assert.False(t, state.Menu())
}

// TestTrackSortsSide covers the sort side of the pickers on its own, for a source that offers no
// order and while gofi keeps no favorites: no menu and no rule, the order in use, and the entries
// chosen, which list nothing new.
func TestTrackSortsSide(t *testing.T) {
	t.Parallel()

	state := twoSources(t)
	side := sorts{state: state}

	assert.Nil(t, side.Names())
	assert.Zero(t, side.Rule())
	assert.Equal(t, 0, side.InUse())
	assert.Nil(t, side.Sort(1), "gofi keeps no favorites")
	assert.Nil(t, side.Sort(0), "the view lists every track already")

	state.favorites = true
	assert.Equal(t, 1, side.InUse())
}

// lastQuery returns the last track query a browser was asked.
func lastQuery(t *testing.T, browser *library.TracksBrowser) catalog.TrackQuery {
	t.Helper()

	require.NotEmpty(t, browser.Queries)

	return browser.Queries[len(browser.Queries)-1]
}

// headerOf returns the header row of the Tracks panel drawn at 120x36.
func headerOf(t *testing.T, state *State) string {
	t.Helper()

	return strings.Split(drawn(t, state).Plain(), "\n")[1]
}

// TestTrackOrders covers a source that lists its tracks in every order:
//   - the sort menu offers each order, and Favorites only below a rule while gofi keeps favorites.
//   - choosing an order lists again from the top in it, with an arrow on its column's title.
//   - choosing the order in use again runs it the other way, with the arrow turned.
//   - a click on a column's title lists in its order.
//   - the favorites alone show no arrow.
//   - a source that offers no order lists by artist, its own way, with no column to click, and the
//     order chosen comes back with the source that offers it.
func TestTrackOrders(t *testing.T) {
	t.Parallel()

	files := listingTracks(t, source.LocalKey, 3, 3)
	local := trackSource(source.LocalKey, localName, files)
	local.TrackSorts = catalog.TrackSorts()
	server := listingTracks(t, designtest.ServerKey, 2, 2)
	state, lineup, _ := newTestTracks(t, boardRows, local, trackSource(designtest.ServerKey, serverName, server))
	landTrackPages(t, state, openActive(state))

	side := sorts{state: state}
	assert.Equal(t, []string{"Artist", "Title", "Album", "Recently added", "Length"}, side.Names())
	assert.Zero(t, side.Rule())
	assert.Contains(t, headerOf(t, state), "Artist↑")

	landTrackPages(t, state, side.Sort(1))
	assert.Equal(t, catalog.TrackTitle, lastQuery(t, files).Sort)
	assert.False(t, lastQuery(t, files).Reversed)
	assert.Zero(t, lastQuery(t, files).Offset, "the listing starts again from the top")
	assert.Equal(t, 1, side.InUse())
	assert.Equal(t, "Title", state.sortText())
	assert.Contains(t, headerOf(t, state), "Title↑")

	landTrackPages(t, state, side.Sort(1))
	assert.True(t, lastQuery(t, files).Reversed, "the order in use runs the other way")
	assert.Contains(t, headerOf(t, state), "Title↓")

	column, marked := designtest.ZoneAt(t, drawn(t, state), "Length")
	require.True(t, marked, "the length's title takes clicks")

	cmd, took := state.Click(column)
	require.True(t, took)
	landTrackPages(t, state, cmd)
	assert.Equal(t, catalog.TrackQuery{Offset: 0, Limit: lastQuery(t, files).Limit, Sort: catalog.TrackLength},
		lastQuery(t, files), "another order runs its own way first")
	assert.Contains(t, headerOf(t, state), "↑Length")

	liked := listingTracks(t, source.LocalKey, 1, 1)
	state.rt.Favorites = liked
	assert.Equal(t, len(catalog.TrackSorts()), side.Rule())

	landTrackPages(t, state, side.Sort(len(catalog.TrackSorts())))
	assert.True(t, state.favorites)
	assert.NotContains(t, headerOf(t, state), "↑", "the favorites list in no column's order")

	landTrackPages(t, state, side.Sort(4))
	require.True(t, lineup.next())
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, catalog.TrackQuery{Offset: 0, Limit: lastQuery(t, server).Limit, Sort: catalog.TrackArtist},
		lastQuery(t, server), "a source that offers no order lists by artist")
	assert.Equal(t, "Artist", state.sortText())

	_, marked = designtest.ZoneAt(t, drawn(t, state), "Title")
	assert.False(t, marked, "a source that offers no order takes no click on a title")

	require.True(t, lineup.next())
	landTrackPages(t, state, openActive(state))
	assert.Equal(t, catalog.TrackLength, lastQuery(t, files).Sort, "the order chosen stays for the session")
}
