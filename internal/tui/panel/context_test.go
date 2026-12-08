// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Cells of the 120x36 board where nothing is drawn: below the queue in the main panel, and in the
// sidebar beside it.
const (
	// blankCol is a column of the main panel.
	blankCol = 60
	// blankRow is a row below the queue's entries.
	blankRow = 20
	// sidebarBlankCol is a column of the sidebar.
	sidebarBlankCol = 5
)

// TestContextClick covers the context menu of an album, which the main panel opens on a right click
// of its row:
//   - titled with the album, with the shared entries after the view's own, Copy last, and Go to
//     artist below the rule, since the local files give the ref of the album's artist and gofi
//     lists them.
//   - its Favorite entry presses the favorite key on the album, after which the entry reads
//     Unfavorite.
//   - a right click on the table's head opens the Albums view's own menu, which acts on no album.
func TestContextClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		title := r.files.Listing[0].Title

		col, row := r.Cell(title)
		r.RightClick(col, row)

		frame := r.Frame()
		require.Contains(t, frame, "─ "+title+" ─")
		assert.Contains(t, frame, "│ Add to playlist…      P │")
		assert.Contains(t, frame, "│ Favorite              * │")
		assert.Contains(t, frame, "│ Copy                    │")
		assert.Contains(t, frame, "│ Go to artist            │")

		// Favorite is the sixth entry, after Open, Play, Shuffle, Add to queue and Add to playlist….
		r.Press(slices.Repeat([]string{keymap.Down}, 5)...)
		r.Press(keymap.Enter)
		synctest.Wait()

		r.RightClick(col, row)
		assert.Contains(t, r.Frame(), "│ Unfavorite            * │", "the album is a favorite")

		r.Press(keymap.Esc)

		col, row = r.Cell("Length")
		r.RightClick(col, row)

		frame = r.Frame()
		require.Contains(t, frame, "─ Albums ─", "the table's head opens the view's own menu")
		assert.Contains(t, frame, "│ Sort…")
		assert.NotContains(t, frame, "Add to playlist…")
	})
}

// TestAddClick covers the middle button on the main panel. On an album's row it adds the album
// to the queue, as the row's Add to queue entry does. A queue entry, whose menu has no Add to
// queue, and the panel's background take nothing, and neither opens a menu.
func TestAddClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		angel := queue.ItemOf(library.LocalTrack("Angel"))

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: angel, ID: 1}}, Current: 0, Status: playback.StatusPlaying, Volume: 1,
		}))
		r.Press(panelview.TabQueue.Key())

		col, row := r.Cell(angel.Title)
		r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseMiddle, Mod: 0})
		r.Send(tea.MouseClickMsg{X: blankCol, Y: blankRow, Button: tea.MouseMiddle, Mod: 0})
		synctest.Wait()
		assert.NotContains(t, r.Frame(), "╭─ "+angel.Title, "no menu opens")

		r.Press(panelview.TabAlbums.Key())

		title := r.files.Listing[0].Title
		col, row = r.Cell(title)

		r.Ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(nil).Once()
		r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseMiddle, Mod: 0})
		synctest.Wait()
	})
}

// TestFavoritesContext covers the context menus of Favorites' rows, each of which is a favorite:
//   - an album takes Open, Add to playlist…, Unfavorite and Copy, then Go to artist.
//   - an artist takes Open, Unfavorite and Copy.
//   - a station takes Play and Unfavorite, and no Copy, since a favorite keeps no stream address.
//   - Unfavorite on the album unmarks it, which takes it off the list.
func TestFavoritesContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, station := favoritesRig(t)

		// tests lists the rows right clicked and the lines their menus show.
		tests := []struct {
			name  string
			lines []string
		}{
			{"Air", []string{"│ Open        enter │", "│ Unfavorite      * │", "│ Copy              │"}},
			{station.Name, []string{"│ Play        enter │", "│ Unfavorite      * │"}},
			{r.files.Listing[1].Title, []string{
				"│ Open              enter │", "│ Add to playlist…      P │", "│ Unfavorite            * │",
				"│ Copy                    │", "│ Go to artist            │",
			}},
		}

		for _, tt := range tests {
			col, row := r.Cell(tt.name)
			r.RightClick(col, row)

			frame := r.Frame()
			require.Contains(t, frame, "─ "+tt.name+" ─", tt.name)

			for _, line := range tt.lines {
				assert.Contains(t, frame, line, tt.name)
			}

			if tt.name == station.Name {
				assert.NotContains(t, frame, "│ Copy", "a favorite station has no Copy")
			}

			r.Press(keymap.Esc)
		}

		// Unfavorite is the album's third entry, after Open and Add to playlist….
		col, row := r.Cell(r.files.Listing[1].Title)
		r.RightClick(col, row)
		r.Press(keymap.Down, keymap.Down, keymap.Enter)
		synctest.Wait()

		assert.Contains(t, r.Frame(), "1–3 of 3", "the album is no favorite")
	})
}

// TestQueueContext covers the context menu of a queue entry, in the Queue view and in the Up next
// panel of a 200-column window:
//   - the Queue view's entry offers the queue's entries, then Add to playlist… and Favorite, then
//     Go to album, since the local files give the ref of the track's album.
//   - an Up next entry offers the same, without Move down on the last entry.
//   - Favorite on the Up next entry marks that entry, not the row of the view the main panel
//     shows.
func TestQueueContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		angel, teardrop := queue.ItemOf(library.LocalTrack("Angel")), queue.ItemOf(library.LocalTrack("Teardrop"))

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: angel, ID: 1}, {Item: teardrop, ID: 2}}, Current: 1,
			Status: playback.StatusPlaying, Volume: 1,
		}))
		r.Press(panelview.TabQueue.Key())

		col, row := r.Cell(angel.Title)
		r.RightClick(col, row)

		frame := r.Frame()
		require.Contains(t, frame, "─ "+angel.Title+" ─")

		for _, line := range []string{
			"│ Play              enter │", "│ Move down             J │", "│ Remove                x │",
			"│ Add to playlist…      P │", "│ Favorite              * │", "│ Go to album             │",
		} {
			assert.Contains(t, frame, line)
		}

		assert.NotContains(t, frame, "Move up", "the first entry")

		r.Press(keymap.Esc)
		r.Size(200, 50)
		r.Press(panelview.TabAlbums.Key())

		col, row = r.Cell(teardrop.Title)
		r.RightClick(col, row)
		require.Contains(t, r.Frame(), "─ "+teardrop.Title+" ─")
		assert.NotContains(t, r.Frame(), "Move down", "the last entry")

		// Favorite is the fifth entry, after Play, Move up, Remove and Add to playlist….
		r.Press(slices.Repeat([]string{keymap.Down}, 4)...)
		r.Press(keymap.Enter)
		synctest.Wait()

		page, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		assert.Equal(t, teardrop.Title, page.Items[0].Title, "the Up next entry is the favorite")
	})
}

// TestPlayingContext covers the menu of what plays, which a right click on the player's title
// opens:
//   - it offers Pause, Stop, Sleep timer…, Next and Previous, then Add to playlist… and Favorite for
//     the current item, then Go to album, Open Now playing and Open Queue.
//   - Favorite marks the current item.
//   - Stop stops playback.
//   - while the Now playing view shows, the menu leaves out Open Now playing.
//   - Sleep timer… opens the timer's choices in place, and End of track sets the timer.
func TestPlayingContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		angel := queue.ItemOf(library.LocalTrack("Angel"))

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: angel, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		}))

		col, row := r.Cell(angel.Title)
		r.RightClick(col, row)

		frame := r.Frame()
		require.Contains(t, frame, "─ "+angel.Title+" ─")

		for _, line := range []string{
			"│ Pause             space │", "│ Stop                    │", "│ Sleep timer…            │",
			"│ Next                  n │", "│ Previous              p │",
			"│ Add to playlist…      P │", "│ Favorite              * │", "│ Go to album             │",
			"│ Open Now playing      o │", "│ Open Queue            5 │",
		} {
			assert.Contains(t, frame, line)
		}

		// Favorite is the seventh entry, after Pause, Stop, Sleep timer…, Next, Previous and Add to
		// playlist….
		r.Press(slices.Repeat([]string{keymap.Down}, 6)...)
		r.Press(keymap.Enter)
		synctest.Wait()

		page, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		assert.Equal(t, angel.Title, page.Items[0].Title)

		r.Press(keymap.NowPlaying)
		r.RightClick(col, row)
		require.Contains(t, r.Frame(), "─ "+angel.Title+" ─")
		assert.NotContains(t, r.Frame(), "Open Now playing", "the view shows")

		r.Ctrl.EXPECT().Stop(mock.Anything).Return(nil).Once()
		r.Press(keymap.Down, keymap.Enter)
		synctest.Wait()

		// Sleep timer… opens the timer's choices in its place, and End of track sets the timer.
		r.RightClick(col, row)
		r.Press(keymap.Down, keymap.Down, keymap.Enter)
		require.Contains(t, r.Frame(), "─ Sleep timer ─")
		assert.Contains(t, r.Frame(), "│ 15 min        │")

		r.Ctrl.EXPECT().SetSleep(mock.Anything, sleep.Timer{At: time.Time{}, TrackEnd: true}).Return(nil).Once()
		r.Press(slices.Repeat([]string{keymap.Down}, 5)...)
		r.Press(keymap.Enter)
		synctest.Wait()
		assert.NotContains(t, r.Frame(), "─ Sleep timer ─", "a choice closes the menu")
	})
}

// TestBackgroundContext covers a right click where the main panel has no zone, which opens the
// view's own menu titled with the view and with no shared entries, and one on the sidebar's empty
// rows, which opens none.
func TestBackgroundContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		angel := queue.ItemOf(library.LocalTrack("Angel"))

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: angel, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
		}))
		r.Press(panelview.TabQueue.Key())

		r.RightClick(blankCol, blankRow)

		frame := r.Frame()
		require.Contains(t, frame, "─ Queue ─")
		assert.Contains(t, frame, "│ Shuffle")
		assert.Contains(t, frame, "│ Clear")
		assert.NotContains(t, frame, "Add to playlist…", "no row, no shared entries")

		r.Press(keymap.Esc)

		before := r.Frame()
		r.RightClick(sidebarBlankCol, blankRow)
		assert.Equal(t, before, r.Frame(), "no menu on the sidebar's empty rows")
	})
}

// TestMenuKeyTargets covers what the menu key opens a menu on beside a view's row:
//   - the Queue view with an empty queue, where the cursor is on no row, opens the view's own menu.
//   - while the Up next panel of a 200-column window has focus, the entry under its cursor.
func TestMenuKeyTargets(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)

		r.Press(panelview.TabQueue.Key(), keymap.ContextMenu)
		require.Contains(t, r.Frame(), "─ Queue ─", "the view's own menu")
		r.Press(keymap.Esc)

		angel, teardrop := queue.ItemOf(library.LocalTrack("Angel")), queue.ItemOf(library.LocalTrack("Teardrop"))

		r.Send(live.StateMsg(playback.State{
			Queue: []queue.Entry{{Item: angel, ID: 1}, {Item: teardrop, ID: 2}}, Current: 1,
			Status: playback.StatusPlaying, Volume: 1,
		}))
		r.Size(200, 50)
		r.Press(panelview.TabAlbums.Key(), keymap.NextFocus, keymap.Down, keymap.ContextMenu)

		frame := r.Frame()
		require.Contains(t, frame, "─ "+teardrop.Title+" ─", "the entry under the Up next panel's cursor")
		assert.Contains(t, frame, "│ Remove")
	})
}

// TestContextHover covers the pointer over the open context menu:
//   - gofi asks the terminal to report every move of the pointer while the menu shows, and to go
//     back to moves with a button held once it closes.
//   - the entry under the pointer takes the menu's cursor, so enter chooses it.
//   - a move over anything else leaves the cursor on its entry.
func TestContextHover(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		title := r.files.Listing[0].Title

		col, row := r.Cell(title)

		opened := r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseRight, Mod: 0})
		require.Contains(t, r.Frame(), "─ "+title+" ─")
		assert.Contains(t, opened, ansi.SetModeMouseAnyEvent, "an open menu follows the pointer")

		entryCol, entryRow := r.Cell("│ Favorite")

		moved := r.Send(tea.MouseMotionMsg{X: entryCol + 2, Y: entryRow, Button: tea.MouseNone, Mod: 0})
		assert.NotContains(t, moved, ansi.SetModeMouseAnyEvent, "the terminal is asked once")

		r.Send(tea.MouseMotionMsg{X: sidebarBlankCol, Y: blankRow, Button: tea.MouseNone, Mod: 0})

		closed := r.Send(r.Key(keymap.Enter))
		assert.Contains(t, closed, ansi.ResetModeMouseAnyEvent+ansi.SetModeMouseButtonEvent,
			"a closed menu leaves the pointer's moves to the terminal")
		synctest.Wait()

		r.RightClick(col, row)
		assert.Contains(t, r.Frame(), "│ Unfavorite            * │", "enter chose the entry under the pointer")
	})
}
