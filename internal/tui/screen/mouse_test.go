// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
)

// Rows of the design layouts the mouse tests read.
const (
	// fullTop is the first row of the full layout's panels, under the header.
	fullTop = 1
	// nowPlayingRows is how many rows the full layout's Now playing panel takes at the bottom.
	nowPlayingRows = 6
	// compactPlayerRows is how many rows the compact layout's player takes at the bottom.
	compactPlayerRows = 5
	// doubleClickWindow is how soon a second click on the same zone pairs with the first.
	doubleClickWindow = 400 * time.Millisecond
)

// TestMouseSetting covers the ui.mouse setting.
//
// On, the view requests every move of the mouse and a click acts. Off, the view leaves the
// mouse to the terminal. A click then changes nothing.
func TestMouseSetting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		on := newMouseRig(t, 120, 36)
		assert.Equal(t, tea.MouseModeAllMotion, on.Screen().View().MouseMode)

		off := rigOver(t, 120, 36, designAlbums(), nil, &rig.Config{
			Settings: map[string]string{settings.MouseKey: "false"}, Options: nil, Sources: nil,
		})
		assert.Equal(t, tea.MouseModeNone, off.Screen().View().MouseMode)

		col, row := on.cellOf(t, "Dummy", 0)

		assert.Nil(t, off.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		assert.True(t, selected(t, off.Rig, "Mezzanine"), "a click with the mouse off changes nothing")

		on.ClickAlone(col, row)
		assert.True(t, selected(t, on.Rig, "Dummy"), "a click with the mouse on selects the row")
	})
}

// TestMouseOffKeepsMenus covers a mouse message sent to a TUI with the mouse off.
//
// An open menu closes on a click outside it while the mouse is on. With the mouse off, the click is
// dropped before the menu receives it, and the menu remains open.
func TestMouseOffKeepsMenus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		off := rigOver(t, 120, 36, designAlbums(), nil, &rig.Config{
			Settings: map[string]string{settings.MouseKey: "false"}, Options: nil, Sources: nil,
		})

		off.Press(keymap.SourceMenu)
		require.True(t, menuShows(off.Rig))

		off.Send(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft, Mod: 0})
		assert.True(t, menuShows(off.Rig), "the click is dropped")
	})
}

// TestDoubleClick covers the double-click.
//
// A second click on the same row within 400 ms opens it, and a second click after that only
// selects. A click on another row between the two keeps the next one from pairing.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		col, row := r.cellOf(t, "Moon Safari", 0)

		r.ClickAlone(col, row)
		time.Sleep(doubleClickWindow + 1)
		r.Click(col, row)
		assert.Equal(t, "Albums", crumb(r.Rig), "a second click after 400 ms only selects")

		r.ClickAlone(col, row)
		time.Sleep(rig.ClickQuick)
		r.Click(col, row+1)
		time.Sleep(rig.ClickQuick)
		r.Click(col, row)
		assert.Equal(t, "Albums", crumb(r.Rig), "a click on another row in between keeps the clicks apart")

		time.Sleep(doubleClickWindow)
		r.Click(col, row)
		assert.Equal(t, "Albums › Moon Safari", crumb(r.Rig), "a second click within 400 ms opens the album")
	})
}

// TestOtherButtons covers the mouse moves that do not click. A release or motion with no drag does
// nothing, and the wheel turned sideways over a row of the list does nothing too.
func TestOtherButtons(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		col, row := r.cellOf(t, "Dummy", 0)

		assert.Nil(t, r.Update(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		assert.Nil(t, r.Update(tea.MouseMotionMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		assert.Nil(t, r.Update(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelLeft, Mod: 0}))
		assert.True(t, selected(t, r.Rig, "Mezzanine"))
	})
}

// TestMiddleClick covers the middle button on a row of the open view. It moves the cursor to the
// row and adds the row's album to the queue, as the row's Add to queue entry does.
func TestMiddleClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		col, row := r.cellOf(t, "Dummy", 0)

		r.Ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(nil).Once()
		r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseMiddle, Mod: 0})
		synctest.Wait()
		assert.True(t, selected(t, r.Rig, "Dummy"), "the cursor moves to the row")
	})
}

// TestMenuTakesClicks covers an open menu taking the mouse:
//   - a click outside it closes it without acting on what is under the pointer.
//   - a click on its border keeps it open.
//   - the wheel over it moves its cursor, and the wheel elsewhere does nothing.
//   - a click on an entry chooses it.
func TestMenuTakesClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.clickText(t, "Local ▾", 1)
		require.True(t, menuShows(r.Rig))

		col, row := r.cellOf(t, "Kind of Blue", 0)
		r.ClickAlone(col, row)
		assert.False(t, menuShows(r.Rig), "a click outside the menu closes it")
		assert.True(t, selected(t, r.Rig, "Mezzanine"), "and does not reach the row under it")

		r.clickText(t, "Local ▾", 1)
		r.Wheel(col, row, tea.MouseWheelDown)
		assert.True(t, selected(t, r.Rig, "Mezzanine"), "the wheel outside the menu does nothing")

		boxCol, boxRow := r.cellOf(t, "╭────────────────╮", 2)
		r.ClickAlone(boxCol, boxRow)
		assert.True(t, menuShows(r.Rig), "a click on the menu's border keeps it open")

		entryCol, entryRow := r.cellOf(t, "● server 1", 2)
		r.Wheel(entryCol, entryRow, tea.MouseWheelDown)
		require.True(t, menuShows(r.Rig), "the wheel over the menu keeps it open")

		r.ClickAlone(entryCol+2, entryRow)
		assert.False(t, menuShows(r.Rig))
		assert.Contains(t, r.Frame(), "▎ ● server 1", "a click on an entry chooses it")
	})
}

// TestHelpTakesClicks covers the help overlay.
//
// The header's hint opens it, and the wheel does nothing while it shows. A click anywhere closes it
// without reaching what is under it.
//
// The cell the test clicks is the play button's while no overlay shows, as a click on a rig of its
// own shows. The controller, which expects no call, then fails the test if the player took the
// click.
func TestHelpTakesClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.clickText(t, "help", 0)
		require.True(t, helpShows(r.Rig))

		col, row := 60, 32
		plain := newMouseRig(t, 120, 36)
		plain.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		plain.ClickAlone(col, row)
		require.True(t, plain.Ctrl.AssertExpectations(t), "the cell holds the play button, which the overlay covers")

		r.Wheel(col, row, tea.MouseWheelUp)
		assert.True(t, helpShows(r.Rig), "the wheel does nothing while the overlay shows")

		r.ClickAlone(col, row)
		assert.False(t, helpShows(r.Rig))
	})
}

// TestColumnSortZones covers the column titles at both layouts, which list the albums in their
// order as the sort menu does.
//
// The titles are Album, Artist and Year. The panel's sort picker names the order.
func TestColumnSortZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			for _, each := range []struct {
				title string
				order catalog.AlbumSort
			}{{"Album", catalog.SortName}, {"Artist", catalog.SortArtist}, {"Year", catalog.SortYear}} {
				r := newMouseRig(t, size[0], size[1])
				_, header := r.cellOf(t, "Length", 0)
				panel := layout.MainPanel(size[0], size[1])
				col, row := r.cellIn(t, each.title, header, panel.Col)

				r.ClickAlone(col, row)
				require.NotEmpty(t, r.local.Queries)
				assert.Equal(t, each.order, r.local.Queries[len(r.local.Queries)-1].Sort,
					"%s at %dx%d", each.title, size[0], size[1])
				assert.Contains(t, r.Lines()[panel.Row], sortLabels[each.order]+" ▾",
					"the picker names the order at %dx%d", size[0], size[1])
			}
		}
	})
}

// sortLabels are the names the Albums view's sort picker gives the local files' orders.
var sortLabels = map[catalog.AlbumSort]string{
	catalog.SortAdded: "Recently added", catalog.SortName: "Name", catalog.SortArtist: "Artist",
	catalog.SortYear: "Year",
}

// TestOtherPickers covers the source pickers of the Artists and Tracks views, which open the
// source menu, and the Tracks view's sort, which opens nothing while gofi keeps no favorites.
func TestOtherPickers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rigOver(t, 120, 36, library.ArtistsBoard(), nil, nil)

		r.clickText(t, "♫ Artists", 0)
		r.clickText(t, "Local ▾", 0)
		assert.True(t, menuShows(r.Rig), "the Artists view's picker")

		tracks := rigOver(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}, nil, nil)

		tracks.clickText(t, "♪ Tracks", 0)
		require.Equal(t, titleOf(panelview.TabTracks), crumb(tracks.Rig))

		before := tracks.Lines()
		col, row := tracks.cellOf(t, "Artist"+style.MenuArrow, 0)
		tracks.ClickAlone(col, row)
		assert.Equal(t, before, tracks.Lines(), "the Tracks view's sort opens nothing")

		tracks.clickText(t, "Local ▾", 0)
		assert.True(t, menuShows(tracks.Rig), "the Tracks view's picker")
	})
}

// TestContextMenu covers the context menu a right click opens on a row of the Tracks view:
//   - the cursor moves to the row, and the menu opens below the pointer, titled with the track. The
//     view's own entries come first, then Add to playlist…, Copy and Details…, then Go to album and
//     Go to artist below a rule.
//   - enter on Play plays from the track, as enter does on the row.
//   - a click on Add to queue adds the track, as a does, and one on Play next has it play next.
//   - Go to album opens the album's detail.
//   - esc closes the menu.
//   - Details… opens the track's details over the main panel, and esc closes them.
//   - a right click on no row opens nothing.
func TestContextMenu(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := rigOver(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}, nil, nil)

		tracks.clickText(t, "♪ Tracks", 0)
		col, row := tracks.cellOf(t, "Glory Box", 0)

		tracks.RightClick(col, row)
		lines := tracks.Lines()
		require.Contains(t, lines[row+1], "─ Glory Box ─", "titled with the track, below the pointer")
		box := len([]rune(lines[row+1][:strings.Index(lines[row+1], "╭")]))
		assert.Equal(t, []string{
			"Play", "Play next", "Add to queue", "Add album", "Add to playlist…", "Copy", "Details…",
			"Go to album", "Go to artist",
		},
			menuLabels(lines[row+2:row+12], box))
		assert.True(t, selected(t, tracks.Rig, "Glory Box"), "the cursor moves to the row")

		tracks.Ctrl.EXPECT().Play(mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
		tracks.Press("enter")
		assert.NotContains(t, tracks.Lines()[row+2], "Play", "a choice closes the menu")

		tracks.RightClick(col, row)
		tracks.Ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(nil).Once()
		tracks.clickText(t, "Add to queue", row)

		tracks.RightClick(col, row)
		tracks.Ctrl.EXPECT().PlayNext(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) == 1 && items[0].Title == "Glory Box"
		})).Return(nil).Once()
		tracks.clickText(t, "Play next", row)

		tracks.RightClick(col, row)
		tracks.Press("esc")
		assert.NotContains(t, tracks.Lines()[row+2], "Play", "esc closes the menu")

		tracks.RightClick(col, row)
		tracks.clickText(t, "Details…", row)
		require.Contains(t, tracks.Frame(), "─ Glory Box ─", "the details show")
		assert.Contains(t, tracks.Frame(), "Artist  Portishead")
		tracks.Press("esc")
		assert.NotContains(t, tracks.Frame(), "Artist  Portishead", "esc closes the details")

		tracks.RightClick(col, row)
		tracks.clickText(t, "Go to album", row)
		assert.Equal(t, "Albums › Dummy", crumb(tracks.Rig))

		before := tracks.Lines()
		tracks.RightClick(0, 0)
		assert.Equal(t, before, tracks.Lines(), "no menu on the header")
	})
}

// TestPickClicks covers clicks with a modifier held on the Tracks view's rows:
//   - ctrl picks one track and shift the tracks from it, which the title counts.
//   - a right click on a track picked opens their menu, titled with their count, with Add to
//     playlist… but without the entries that act on one track, and Play next queues them all.
//   - a plain click drops them.
func TestPickClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := rigOver(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}, nil, nil)

		tracks.clickText(t, "♪ Tracks", 0)
		col, glory := tracks.cellOf(t, "Glory Box", 0)
		_, midnight := tracks.cellOf(t, "Midnight in a Perfect World", 0)

		tracks.Send(tea.MouseClickMsg{X: col, Y: glory, Button: tea.MouseLeft, Mod: tea.ModCtrl})
		tracks.Send(tea.MouseClickMsg{X: col, Y: midnight, Button: tea.MouseLeft, Mod: tea.ModShift})
		require.Contains(t, tracks.Lines()[1], "Tracks 8,412 · 3 selected")

		tracks.RightClick(col, midnight)
		lines := tracks.Lines()
		require.Contains(t, lines[midnight+1], "─ 3 tracks ─")
		box := len([]rune(lines[midnight+1][:strings.Index(lines[midnight+1], "╭")]))
		assert.Equal(t, []string{"Play", "Play next", "Add to queue", "Add to playlist…"},
			menuLabels(lines[midnight+2:midnight+6], box), "the rig keeps no favorites")

		tracks.Ctrl.EXPECT().PlayNext(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) == 3 && items[0].Title == "Glory Box"
		})).Return(nil).Once()
		tracks.clickText(t, "Play next", midnight)

		tracks.Click(col, glory)
		assert.NotContains(t, tracks.Lines()[1], "selected", "a plain click drops the tracks picked")
	})
}

// TestMenuKey covers the menu key opening the context menu of the row under the cursor at the row,
// as a right click on it does:
//   - shift+f10 opens the menu of the track under the Tracks view's cursor.
//   - the Menu key does the same.
//   - in the mini layout the key opens nothing.
func TestMenuKey(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := rigOver(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}, nil, nil)

		tracks.clickText(t, "♪ Tracks", 0)
		_, row := tracks.cellOf(t, "Glory Box", 0)
		tracks.clickText(t, "Glory Box", 0)

		for _, key := range []string{keymap.ContextMenu, keymap.ContextMenuKey} {
			tracks.Press(key)
			require.Contains(t, tracks.Lines()[row+1], "─ Glory Box ─", "%s opens the menu below the row", key)

			tracks.Press("esc")
			assert.NotContains(t, tracks.Lines()[row+1], "─ Glory Box ─")
		}

		tracks.Size(37, 12)
		before := tracks.Lines()
		tracks.Press(keymap.ContextMenu)
		assert.Equal(t, before, tracks.Lines(), "no menu in the mini layout")
	})
}

// TestDetailContextMenu covers a right click on a track of the album detail opening its context
// menu, titled with the track, with the detail's own entries first.
func TestDetailContextMenu(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.DoubleClick(r.cellOf(t, "Mezzanine", fullTop))
		require.Equal(t, "Albums › Mezzanine", crumb(r.Rig))

		col, row := r.cellOf(t, "Teardrop", fullTop)
		r.RightClick(col, row)

		lines := r.Lines()
		require.Contains(t, lines[row+1], "─ Teardrop ─")

		box := len([]rune(lines[row+1][:strings.Index(lines[row+1], "╭")]))
		assert.Equal(t, []string{"Play", "Play next", "Add to queue", "Add album"},
			menuLabels(lines[row+2:row+6], box))
	})
}

// TestContextMenuCopy covers the Copy entry of a track's context menu, which copies the track's
// artist and title and shows a toast that says what it copied.
func TestContextMenuCopy(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := rigOver(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}, nil, nil)

		tracks.clickText(t, "♪ Tracks", 0)
		col, row := tracks.cellOf(t, "Glory Box", 0)

		tracks.RightClick(col, row)
		box := len([]rune(tracks.Lines()[row+1][:strings.Index(tracks.Lines()[row+1], "╭")]))
		require.Equal(t, "Copy", menuLabels(tracks.Lines()[row+7:row+8], box)[0], "Copy is the sixth entry")

		tracks.HoldTimers()
		tracks.Click(box+layout.Margin, row+7)
		assert.Equal(t, []rig.Toast{{Title: "Copied", Body: "Portishead - Glory Box"}}, tracks.Toasts())
	})
}

// TestAlbumContextMenu covers a right click on an album of the Albums view opening its context
// menu, titled with the album, and its entries:
//   - Play plays the album from its first track, and Shuffle turns shuffle on first.
//   - Open, the first entry, opens the album's detail, as enter does.
//   - Go to artist opens the artist's albums.
func TestAlbumContextMenu(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		col, row := r.cellOf(t, "Mezzanine", fullTop)

		r.RightClick(col, row)
		lines := r.Lines()
		require.Contains(t, lines[row+1], "─ Mezzanine ─", "titled with the album, below the pointer")
		box := len([]rune(lines[row+1][:strings.Index(lines[row+1], "╭")]))
		assert.Equal(t, []string{"Open", "Play", "Shuffle", "Add to queue", "Add to playlist…", "Copy", "Go to artist"},
			menuLabels(lines[row+2:row+10], box))

		// Play and Shuffle are the second and third entries, below the title and Open.
		r.Ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()
		r.Click(box+layout.Margin, row+3)
		synctest.Wait()

		r.RightClick(col, row)
		r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.Ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()
		r.Click(box+layout.Margin, row+4)
		synctest.Wait()

		r.RightClick(col, row)
		r.Press("enter")
		assert.Equal(t, "Albums › Mezzanine", crumb(r.Rig), "Open opens the album's detail")

		r.Press("esc")
		r.RightClick(col, row)
		r.clickText(t, "Go to artist", row)
		assert.Equal(t, "Albums › Massive Attack", crumb(r.Rig), "the artist's albums")
	})
}

// menuLabels returns the labels of the context menu's entries on rows, read from the box's left
// border. The rule and the bottom border have no label.
//
// Parameters:
//   - rows: the menu's rows below its title, the rule among them.
//   - box: the column of the box's left border.
//
// Returns:
//   - []string: the labels, in order.
func menuLabels(rows []string, box int) []string {
	var labels []string

	for _, row := range rows {
		inside, ok := strings.CutPrefix(string([]rune(row)[box:]), "│ ")
		if !ok {
			continue
		}

		if label, _, _ := strings.Cut(strings.TrimSpace(inside), "  "); label != "" {
			labels = append(labels, label)
		}
	}

	return labels
}

// TestViewKeepsFrame covers the update keeping the frame it drew, which View renders and which
// matches drawing it again.
//
// A model that opens again keeps no frame and draws its first anew. With the mouse off and no
// sixel, the update still keeps the frame it drew, since a scrolling title moves with each frame,
// and the view leaves the mouse to the terminal.
func TestViewKeepsFrame(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		on := newMouseRig(t, 120, 36)
		require.True(t, screen.KeptFrame(on.Screen()), "the update kept the frame it drew")
		assert.Equal(t, on.Screen().Frame().Render(), on.Screen().View().Content, "the frame the update kept")

		on.Screen().Init()
		assert.False(t, screen.KeptFrame(on.Screen()), "a model that opens again draws anew")
		assert.Equal(t, on.Screen().Frame().Render(), on.Screen().View().Content, "a model that opens again draws anew")

		off := rigOver(t, 120, 36, designAlbums(), nil, &rig.Config{
			Settings: map[string]string{settings.MouseKey: "false"}, Options: nil, Sources: nil,
		})

		off.Size(120, 36)
		assert.True(t, screen.KeptFrame(off.Screen()), "with the mouse off and no sixel, the update keeps its frame")
		assert.Equal(t, off.Screen().Frame().Render(), off.Screen().View().Content, "the frame the update kept")
		assert.Equal(t, tea.MouseModeNone, off.Screen().View().MouseMode, "the view leaves the mouse to the terminal")
	})
}

// TestReattachForgetsClick covers a click before a reattach and one on the same row 100 ms after
// it.
//
// They do not pair as a double-click. The second only selects the row, as the first did.
// Without the reattach, the same two clicks open the album.
func TestReattachForgetsClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// clicks is a pair of clicks on Moon Safari, 100 ms apart, with a step run between them.
		// It returns the path to the open view.
		clicks := func(between func(r *mouseRig)) string {
			r := newMouseRig(t, 120, 36)
			col, row := r.cellOf(t, "Moon Safari", 0)

			r.ClickAlone(col, row)
			require.Equal(t, "Albums", crumb(r.Rig), "a click selects the row")

			between(r)
			r.Size(120, 36)

			time.Sleep(rig.ClickQuick)
			r.Click(col, row)

			return crumb(r.Rig)
		}

		reattach := func(r *mouseRig) { r.Screen().Reattach() }
		stay := func(*mouseRig) {}

		assert.Equal(t, "Albums", clicks(reattach), "the click after the reattach only selects")
		assert.Equal(t, "Albums › Moon Safari", clicks(stay), "the same clicks without it open the album")
	})
}

// TestToastClickOpensTheLog covers a click on a failure's toast, which opens Settings on its Log
// section with the cursor on the failure's entry. A click on any other toast only dismisses it.
func TestToastClickOpensTheLog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		recent := logging.NewRecent()
		log := zerolog.New(recent)
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil, Recent: recent, Log: &log})
		r.Size(120, 36)

		r.Update(ask.ToastMsg{Err: nil, Title: ask.CopiedTitle, Body: "Angel", Kind: ask.Info})
		r.ClickText(ask.CopiedTitle)
		assert.NotContains(t, r.Frame(), ask.CopiedTitle)
		assert.NotContains(t, r.Frame(), "Settings › Log", "a toast without a failure opens nothing")

		failed := errors.New("save theme: read-only file system")
		r.Update(ask.ToastMsg{Err: failed, Title: "Could not save theme", Body: ask.FailureBody(failed), Kind: ask.Error})
		log.Warn().Msg("later")
		r.ClickText("Could not save theme")

		frame := r.Frame()
		assert.Contains(t, frame, "Settings › Log")
		assert.Contains(t, frame, "warning · view action failed")
		assert.NotContains(t, frame, style.GlyphFailed+" Could not save theme", "the toast is dismissed")
	})
}
