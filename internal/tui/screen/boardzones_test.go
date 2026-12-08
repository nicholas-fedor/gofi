// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// gesture is what a board test does with the mouse over a zone.
type gesture int

// boardZone is one zone of the mouse zones board as a test uses it: the text it shows, what
// the mouse does there, and what that must change.
type boardZone struct {
	// expect sets up the controller calls the gesture makes, or is nil.
	expect func(ctrl *mocks.MockControls)
	// check asserts what the gesture changed, or is nil when expect says it all.
	check func(t *testing.T, r *mouseRig) bool
	// name names the zone.
	name string
	// text is the text the gesture is made on, looked for from the starting row down.
	text string
	// from is the first row the text is looked for on.
	from int
	// how is the gesture.
	how gesture
}

// The gestures of the board tests.
const (
	// click clicks the text.
	click gesture = iota
	// double double-clicks the text.
	double
	// wheelDown turns the wheel down over the text.
	wheelDown
	// wheelUp turns the wheel up over the text.
	wheelUp
)

// TestBoardZonesFull covers each zone of the mouse zones board at 120x36, by clicking or
// scrolling it on the full layout of the Albums board.
func TestBoardZonesFull(t *testing.T) {
	t.Parallel()

	zones := append(commonZones(36-nowPlayingRows), []boardZone{
		{name: "view nav sources", text: "SOURCES", check: onTab(panelview.TabSources)},
		{name: "view nav artists", text: "♫ Artists", check: onTab(panelview.TabArtists)},
		{name: "view nav tracks", text: "♪ Tracks", check: onTab(panelview.TabTracks)},
		{name: "view nav queue", text: "≡ Queue", check: onTab(panelview.TabQueue)},
		{name: "view nav radio", text: "◎ Radio", check: onTab(panelview.TabRadio)},
		{name: "source row", text: "server 1", check: func(_ *testing.T, r *mouseRig) bool {
			return strings.Contains(r.Frame(), "▎ ● server 1")
		}},
		{name: "settings", text: "⚙ Settings", check: func(_ *testing.T, r *mouseRig) bool {
			return strings.HasPrefix(crumb(r.Rig), "Settings")
		}},
	}...)

	runBoardZones(t, 120, 36, zones)
}

// TestBoardZonesCompact covers the same zones on the compact layout at 80x24, which has the tab
// strip in place of the sidebar and no cover art.
func TestBoardZonesCompact(t *testing.T) {
	t.Parallel()

	zones := commonZones(24 - compactPlayerRows)
	for _, each := range panelview.AllTabs() {
		zones = append(zones, boardZone{
			name: "tab " + titleOf(each), text: each.Key() + " " + titleOf(each), check: onTab(each),
		})
	}

	runBoardZones(t, 80, 24, zones)
}

// runBoardZones runs each zone of a table on a rig of its own at a window size.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - zones: the zones.
func runBoardZones(t *testing.T, width, height int, zones []boardZone) {
	t.Helper()

	for _, tt := range zones {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r := newMouseRig(t, width, height)
				if tt.expect != nil {
					tt.expect(r.Ctrl)
				}

				col, row := r.cellOf(t, tt.text, tt.from)

				switch tt.how {
				case click:
					r.ClickAlone(col, row)
				case double:
					r.DoubleClick(col, row)
				case wheelDown:
					r.Wheel(col, row, tea.MouseWheelDown)
				case wheelUp:
					r.Wheel(col, row, tea.MouseWheelUp)
				default:
					require.Failf(t, "no such gesture", "%d", tt.how)
				}

				if tt.check != nil {
					assert.True(t, tt.check(t, r), "%s at %dx%d", tt.name, width, height)
				}
			})
		})
	}
}

// commonZones returns the zones both layouts draw, the player's from its first row on.
//
// Parameters:
//   - player: the player's first row.
//
// Returns:
//   - []boardZone: the zones.
func commonZones(player int) []boardZone {
	return []boardZone{
		{name: "search", text: "Search artists", check: func(t *testing.T, r *mouseRig) bool {
			t.Helper()

			return crumb(r.Rig) == "Search" && searchTyping(t, r.Rig)
		}},
		{name: "help", text: "help", check: func(_ *testing.T, r *mouseRig) bool { return helpShows(r.Rig) }},
		{name: "grid", text: "▦ Grid", check: func(_ *testing.T, r *mouseRig) bool { return gridOn(r.Rig) }},
		{name: "list", text: "≡ List", check: func(_ *testing.T, r *mouseRig) bool { return !gridOn(r.Rig) }},
		{name: "source picker", text: "Local ▾", check: func(_ *testing.T, r *mouseRig) bool {
			return menuShows(r.Rig)
		}},
		{name: "sort menu", text: "Recently added", check: func(_ *testing.T, r *mouseRig) bool {
			return menuShows(r.Rig)
		}},
		{name: "row click", text: "Dummy", check: func(t *testing.T, r *mouseRig) bool {
			t.Helper()

			return selected(t, r.Rig, "Dummy")
		}},
		{name: "row double-click", text: "Dummy", how: double, check: func(_ *testing.T, r *mouseRig) bool {
			return crumb(r.Rig) == "Albums › Dummy"
		}},
		{name: "row wheel", text: "Dummy", how: wheelDown, check: func(_ *testing.T, r *mouseRig) bool {
			// The list scrolls 3 rows, so the footer's range starts at the fourth album.
			return slices.ContainsFunc(r.Lines(), func(line string) bool {
				return strings.Contains(line, " 4–") && strings.Contains(line, " of 1,046")
			})
		}},
		{name: "now playing view", text: "Dissolved Girl", from: player, check: func(_ *testing.T, r *mouseRig) bool {
			return crumb(r.Rig) == "Now playing"
		}},
		{name: "queue", text: "Man Next Door", from: player, check: onTab(panelview.TabQueue)},
		{name: "shuffle", text: style.GlyphShuffle, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		}},
		{name: "prev track", text: style.GlyphPrevBar + style.GlyphPrev, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Prev(mock.Anything).Return(nil).Once()
		}},
		{name: "play / pause", text: style.GlyphPauseLeft, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		}},
		{name: "next track", text: style.GlyphNext + style.GlyphNextBar, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()
		}},
		{name: "repeat", text: style.GlyphRepeat, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once()
		}},
		{name: "volume", text: "♪ 72%", from: player, how: wheelUp, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().SetVolume(mock.Anything, designtest.VolumeNear(0.73)).Return(nil).Once()
		}},
		{name: "seek", text: style.GlyphFill, from: player, expect: func(ctrl *mocks.MockControls) {
			ctrl.EXPECT().Seek(mock.Anything, time.Duration(0)).Return(nil).Once()
		}},
	}
}

// onTab returns the check that a view is open and shows, as the header names it.
//
// Parameters:
//   - want: the view.
//
// Returns:
//   - func(*testing.T, *mouseRig) bool: the check.
func onTab(want panelview.TabNumber) func(t *testing.T, r *mouseRig) bool {
	return func(_ *testing.T, r *mouseRig) bool { return crumb(r.Rig) == titleOf(want) }
}
