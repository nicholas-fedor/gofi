// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Cells of the full layout the click tests read.
const (
	// artCol is the column of the full layout's cover art, inside the Now playing panel.
	artCol = 2
	// upNextWidth is the width of the Up next panel of the widest layouts.
	upNextWidth = 40
	// upNextTitleInset is how far the Up next panel's titles start from the inside of its left
	// border, from the 200x50 board.
	upNextTitleInset = 3
)

// TestNowViewZone covers the art and the info block.
//
// A click opens the Now playing view in place of the search or the Settings view, closing them. A
// second click closes it. The compact layout's info block opens it too.
func TestNowViewZone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		top := 36 - nowPlayingRows

		r.clickText(t, "Search artists", 0)
		r.clickText(t, "Mezzanine · 1998", top)
		require.Equal(t, "Now playing", crumb(r.Rig), "the Now playing view shows in the search's place")

		r.clickText(t, "Massive Attack", top)
		assert.NotEqual(t, "Now playing", crumb(r.Rig), "a second click closes the view")

		r.clickText(t, "⚙ Settings", 0)
		r.ClickAlone(artCol, top+1)
		assert.Equal(t, "Now playing", crumb(r.Rig), "the Now playing view shows in the Settings view's place")

		compact := newMouseRig(t, 80, 24)
		compact.clickText(t, "Massive Attack", 24-compactPlayerRows)
		assert.Equal(t, "Now playing", crumb(compact.Rig))
	})
}

// TestInfoLinks covers the artist and album rows of the player's info block on a track whose refs
// its source knows.
//
// The artist row opens the artist's albums on the track's source, and the album row the album's
// detail, each closing the Now playing view. The detail's artist opens the artist's albums too. On
// a source the TUI does not list, both rows open the
// Now playing view as the title does, and a double-click on one opens it once.
func TestInfoLinks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		top := 36 - nowPlayingRows
		st := designtest.State()
		item := &st.Queue[st.Index()].Item
		item.Source, item.ArtistRef, item.AlbumRef = "server:1", "artist-7", "album-3"
		r.Send(live.StateMsg(st))

		r.Press("o")
		r.clickText(t, "Massive Attack", top)
		assert.Equal(t, "Albums › Massive Attack", crumb(r.Rig), "the artist's albums")
		assert.Contains(t, r.Lines()[fullTop], "source server 1", "on the track's source")

		r.Press("o")
		r.clickText(t, "Mezzanine · 1998", top)
		assert.Equal(t, "Albums › Mezzanine", crumb(r.Rig), "the album's detail")

		r.clickText(t, "Massive Attack", fullTop)
		assert.Equal(t, "Albums › Massive Attack", crumb(r.Rig), "the detail's artist")

		item.Source = "youtube:1"
		r.Send(live.StateMsg(st))
		r.clickText(t, "Massive Attack", top)
		assert.Equal(t, "Now playing", crumb(r.Rig), "a source the TUI does not list")

		r.DoubleClick(r.cellOf(t, "Mezzanine · 1998", top))
		assert.NotEqual(t, "Now playing", crumb(r.Rig), "a double-click closes the view once")
	})
}

// TestNowViewLinks covers the links of the Now playing view on a track whose refs its source
// knows. Each closes the view:
//   - the up next heading opens the Queue view.
//   - the Source row opens the Sources view with the source's card in focus, which t then tests.
//   - the artist opens the artist's albums, and the album line the album's detail.
//
// The Settings view opens at Scrobbling when the view's Scrobble row asks for it.
func TestNowViewLinks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		st := designtest.State()
		item := &st.Queue[st.Index()].Item
		item.Source, item.ArtistRef, item.AlbumRef = "server:1", "artist-7", "album-3"
		r.Send(live.StateMsg(st))

		// tests lists each link with the breadcrumb of what it opens.
		tests := []struct {
			// text is the link's text, the first on the frame.
			text string
			// want is the breadcrumb.
			want string
		}{
			{text: "UP NEXT", want: "Queue"},
			{text: "server 1", want: "Sources"},
			{text: "Massive Attack", want: "Albums › Massive Attack"},
			{text: "Mezzanine · 1998", want: "Albums › Mezzanine"},
		}

		for _, tt := range tests {
			r.Press("o")
			require.Equal(t, "Now playing", crumb(r.Rig))

			r.clickText(t, tt.text, 0)
			assert.Equal(t, tt.want, crumb(r.Rig), tt.text)

			if tt.want == "Sources" {
				r.Press("t")
				assert.Equal(t, 1, r.tested.Tests, "the server's card is in focus")
			}
		}

		r.Send(panelview.OpenSettingsMsg{Section: panelview.SettingsScrobbling})
		assert.Equal(t, "Settings › Scrobbling", crumb(r.Rig))
	})
}

// TestQueueViewZone covers the next track at the right of the players, which opens the Queue
// view.
//
// The Next label and the next track's rows open it, from the Now playing view too.
func TestQueueViewZone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			r := newMouseRig(t, size[0], size[1])
			top := size[1] - compactPlayerRows
			if layout.For(size[0], size[1]) == layout.Full {
				top = size[1] - nowPlayingRows
			}

			r.clickText(t, "Dissolved Girl", top)
			r.clickText(t, "Next", top)
			assert.Equal(t, "Queue", crumb(r.Rig), "%dx%d", size[0], size[1])
		}
	})
}

// TestMiniZones covers the mini players.
//
// The controls drive the controller, and the progress bar seeks. The up next rows take the cursor
// and play on a double-click. They scroll with the wheel. The shortest player shows the elapsed
// time in place of the bar, so it has nothing to seek. At 37 columns the favorite star leaves no
// room for the length.
func TestMiniZones(t *testing.T) {
	t.Parallel()

	// tests lists each mini size with how many up next rows it draws and whether it draws the
	// progress bar.
	tests := []struct {
		width, height, upNext int
		bar                   bool
	}{
		{width: 60, height: 12, upNext: 4, bar: true},
		{width: 37, height: 12, upNext: 4, bar: true},
		{width: 37, height: 8, upNext: 1, bar: true},
		{width: 37, height: 6, upNext: 0, bar: true},
		{width: 37, height: 5, upNext: 0, bar: false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.width, tt.height), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := newMouseRig(t, tt.width, tt.height)
				r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
				r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()

				r.clickText(t, style.GlyphPauseLeft, 0)
				r.clickText(t, style.GlyphNext+style.GlyphNextBar, 0)

				if tt.bar {
					r.Ctrl.EXPECT().Seek(mock.Anything, mock.AnythingOfType("time.Duration")).Return(nil).Once()
					r.clickText(t, style.GlyphKnob, 0)
				} else {
					// The controller expects no seek, so a click on the elapsed time seeks nothing.
					r.clickText(t, "2:07", 0)
				}

				if tt.upNext == 0 {
					return
				}

				if tt.upNext > 1 {
					col, row := r.cellOf(t, "Black Milk", 0)
					r.ClickAlone(col, row)
					assert.True(t, selected(t, r.Rig, "Black Milk"))

					r.Wheel(col, row, tea.MouseWheelDown)
					assert.True(t, selected(t, r.Rig, "Mezzanine"))
				}

				st := designtest.State()
				r.Ctrl.EXPECT().Jump(mock.Anything, st.UpNext()[0].ID).Return(nil).Once()

				col, row := r.cellOf(t, "Man Next Door", 0)
				r.DoubleClick(col, row)
				assert.True(t, selected(t, r.Rig, "Man Next Door"))
			})
		})
	}
}

// TestIdlePlayer covers the player with nothing current.
//
// The controls still take clicks, and no volume shows to scroll.
//
// The wheel turns over the cell a playing player shows its volume at, and the controller, which
// expects no change of volume, tells that nothing there takes it.
func TestIdlePlayer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		volCol, volRow := r.cellOf(t, "♪ 72%", 36-nowPlayingRows)

		r.Send(live.StateMsg(playback.State{}))

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.clickText(t, style.GlyphPlay, 36-nowPlayingRows)

		for _, row := range r.Lines()[36-nowPlayingRows:] {
			assert.NotContains(t, row, "%", "no volume shows")
		}

		r.Wheel(volCol, volRow, tea.MouseWheelUp)
	})
}

// TestModeIconClicks covers a click on either cell of the shuffle or repeat icon doing what s
// and r do, in the full layout and the compact one.
func TestModeIconClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			r := newMouseRig(t, size[0], size[1])
			from := size[1] - nowPlayingRows

			r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
			r.Ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once()

			col, row := r.cellOf(t, style.GlyphShuffle, from)
			r.ClickAlone(col+1, row)

			col, row = r.cellOf(t, style.GlyphRepeat, from)
			r.ClickAlone(col, row)
		}
	})
}

// TestEndTimeClick covers a click on the time at the end of the progress, which turns it from the
// length to the time left and back. A double-click turns it once. The time shows the same in
// every player, as the mini player at 60x12 shows it too.
func TestEndTimeClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		top := 36 - nowPlayingRows

		r.Click(r.cellOf(t, "6:05", top))
		assert.Contains(t, r.Frame(), "-3:58", "the time left shows")
		assert.NotContains(t, strings.Join(r.Lines()[top:], "\n"), "6:05")

		r.DoubleClick(r.cellOf(t, "-3:58", top))
		assert.Contains(t, r.Frame(), "6:05", "a double-click turns it back once")

		r.Click(r.cellOf(t, "6:05", top))
		r.Size(60, 12)
		assert.Contains(t, r.Frame(), "-3:58", "every player shows the time left")
	})
}

// TestDoubleClickToggles covers a double-click on a control that turns something on or off acting
// once, as a single click does.
//
// Play and pause, shuffle, the mute, the info block and Settings each act once. The controller
// expects one call for each, so a second call fails the test. The skip control and repeat take
// both clicks. The fake controller keeps its state, so each repeat click asks for the same next
// mode.
func TestDoubleClickToggles(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		top := 36 - nowPlayingRows

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.Ctrl.EXPECT().SetMuted(mock.Anything, true).Return(nil).Once()
		r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Twice()
		r.Ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Twice()

		r.DoubleClick(r.cellOf(t, style.GlyphPauseLeft, top))
		r.DoubleClick(r.cellOf(t, style.GlyphShuffle, top))
		r.DoubleClick(r.cellOf(t, "♪ 72%", top))
		r.DoubleClick(r.cellOf(t, style.GlyphNext+style.GlyphNextBar, top))
		r.DoubleClick(r.cellOf(t, style.GlyphRepeat, top))

		r.DoubleClick(r.cellOf(t, "Mezzanine · 1998", top))
		assert.Equal(t, "Now playing", crumb(r.Rig), "the Now playing view opens and stays open")

		r.DoubleClick(r.cellOf(t, "⚙ Settings", 0))
		assert.Equal(t, "Settings › Appearance", crumb(r.Rig), "the Settings view opens and stays open")
	})
}

// longQueue returns a playing queue of n three-minute tracks with the entry at current playing.
//
// Parameters:
//   - n: how many tracks the queue holds.
//   - current: the place of the playing entry.
//
// Returns:
//   - playback.State: the state.
func longQueue(n, current int) playback.State {
	st := playback.State{Volume: 1, Status: playback.StatusPlaying}
	for i := range n {
		st.Queue = append(st.Queue, queue.Entry{ID: uint64(i + 1), Item: queue.Item{
			Title: "Track " + strconv.Itoa(i+1), Duration: designtest.MinSec(3, 0),
		}})
	}

	st.Current = st.Queue[current].ID

	return st
}

// TestUpNextPanelMouse covers the Up next panel of a 200-column window.
//
// A click on an entry plays nothing. A double-click plays it, as the Queue view's rows do. The
// wheel scrolls the entries of a queue longer than the panel 3 rows a step.
func TestUpNextPanelMouse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 200, 50)
		panel := 200 - upNextWidth
		st := designtest.State()
		next := st.UpNext()

		// The panel lists the queue from its first entry, the current one, so Black Milk is third.
		col, row := r.cellIn(t, "Black Milk", fullTop+3, panel)
		r.ClickAlone(col, row)

		r.Ctrl.EXPECT().Jump(mock.Anything, next[1].ID).Return(nil).Once()
		r.DoubleClick(col, row)

		r.Send(live.StateMsg(longQueue(80, 40)))

		top := r.Lines()[fullTop+1]
		require.Contains(t, top, "Track 36", "the panel follows the current entry")

		r.Wheel(panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelDown)
		assert.Contains(t, r.Lines()[fullTop+1], "Track 39")

		r.Wheel(panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
		r.Wheel(panel+upNextTitleInset+1, fullTop+1, tea.MouseWheelUp)
		assert.Contains(t, r.Lines()[fullTop+1], "Track 33")
	})
}

// TestNowViewUpNextMouse covers a double-click on an entry of the Now playing view's up next
// list, which plays it as the Queue view's rows do.
func TestNowViewUpNextMouse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		r.Press("o")
		require.Equal(t, "Now playing", crumb(r.Rig))

		st := designtest.State()
		next := st.UpNext()
		col, row := r.cellOf(t, "Black Milk", fullTop)

		r.Ctrl.EXPECT().Jump(mock.Anything, next[1].ID).Return(nil).Once()
		r.DoubleClick(col, row)
	})
}
