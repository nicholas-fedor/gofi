// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"errors"
	"image/color"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/query"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// Test fixtures shared across the package's tests.
var (
	// errRefused is the error the mock controller returns to test error handling.
	errRefused = errors.New("refused")
	// pointerProbe asks the terminal its cell size and whether it reports the pointer in pixels.
	pointerProbe = query.Terminal(graphics.CellQuery + ansi.RequestModeMouseExtSgrPixel)
)

// newTestModel builds the TUI over no sources at the 37x12 mini player's size, showing the design
// state and driven by a mock controller with no expectations set.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - appearance: the appearance setting, which is auto, dark, or light.
//
// Returns:
//   - *rig.Rig: the rig, whose Ctrl takes the expectations.
func newTestModel(t *testing.T, appearance string) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.AppearanceKey: appearance}, Options: nil, Sources: []source.Connection{},
	})
	r.Size(37, 12)
	r.Send(live.StateMsg(designtest.State()))

	return r
}

// TestKeysDriveTheController covers each playback key calling the controller, in order, with the
// argument the design state implies.
func TestKeysDriveTheController(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")

		mock.InOrder(
			r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().Next(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().Prev(mock.Anything).Return(nil).Once(),
			r.Ctrl.EXPECT().Seek(mock.Anything, designtest.MinSec(2, 12)).Return(nil).Once(),
			r.Ctrl.EXPECT().Seek(mock.Anything, designtest.MinSec(1, 37)).Return(nil).Once(),
			r.Ctrl.EXPECT().SetVolume(mock.Anything, designtest.VolumeNear(0.77)).Return(nil).Once(),
			r.Ctrl.EXPECT().SetVolume(mock.Anything, designtest.VolumeNear(0.67)).Return(nil).Once(),
			r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
			r.Ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once(),
		)

		for _, key := range []string{"space", "n", "p", "right", "shift+left", "+", "-", "s", "r"} {
			r.Pressed(key)
		}
	})
}

// TestSeekDoesNotGoBelowZero covers a backward seek near the start clamping to zero.
func TestSeekDoesNotGoBelowZero(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")

		st := designtest.State()
		st.Position = 2 * time.Second
		r.Send(live.StateMsg(st))

		r.Ctrl.EXPECT().Seek(mock.Anything, time.Duration(0)).Return(nil).Once()

		r.Pressed("left")
	})
}

// TestMuteRestoresVolume covers mute asking the controller to mute the output, and a second mute,
// once the state shows it muted, asking it to bring the volume back.
func TestMuteRestoresVolume(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")

		mock.InOrder(
			r.Ctrl.EXPECT().SetMuted(mock.Anything, true).Return(nil).Once(),
			r.Ctrl.EXPECT().SetMuted(mock.Anything, false).Return(nil).Once(),
		)

		r.Pressed("m")

		muted := designtest.State()
		muted.Muted = true
		r.Send(live.StateMsg(muted))

		r.Pressed("m")
	})
}

// TestCursorAndJump covers the list movement keys and their bounds, and enter jumping to the entry
// under the cursor.
//
// A shorter queue clamps the cursor, and enter does nothing on an empty queue.
//
// Enter plays the up next entry under the cursor. The test reads each place the cursor moves to
// as the entry that enter has the controller play.
func TestCursorAndJump(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")
		st := designtest.State()
		next := st.UpNext()

		// cursorOn asks for enter to play the up next entry at a place, and presses it.
		cursorOn := func(at int, msg string) {
			t.Helper()

			r.Ctrl.EXPECT().Jump(mock.Anything, next[at].ID).Return(nil).Once()
			r.Press("enter")
			assert.True(t, r.Ctrl.AssertExpectations(t), msg)
		}

		r.Press("j", "down", "k")
		cursorOn(1, "j, down and k leave the cursor on the second entry")

		r.Press("G")
		require.Len(t, next, 12, "twelve entries follow the current one")
		cursorOn(11, "G moves to the last entry")

		r.Press("j")
		cursorOn(11, "the cursor stops at the end")

		r.Press("g", "up")
		cursorOn(0, "g and up leave the cursor on the first entry")

		r.Press("j", "j", "j", "j", "j")
		cursorOn(5, "five j move the cursor five places")

		short := designtest.State()
		short.Queue = short.Queue[:3]
		shortNext := short.UpNext()

		r.Send(live.StateMsg(short))
		r.Ctrl.EXPECT().Jump(mock.Anything, shortNext[1].ID).Return(nil).Once()
		r.Press("enter")

		r.Send(live.StateMsg(playback.State{}))
		assert.Nil(t, r.Pressed("enter"), "enter does nothing on an empty queue")
	})
}

// TestQuitAndErrors covers a controller error coming back as an [ask.CallFailedMsg] the TUI
// absorbs, and q and ctrl+c quitting.
func TestQuitAndErrors(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")
		r.Ctrl.EXPECT().Next(mock.Anything).Return(errRefused).Once()

		msg := r.Pressed("n")
		assert.Equal(t, ask.CallFailedMsg{Err: errRefused}, msg)
		assert.Nil(t, r.Update(msg))

		assert.Equal(t, tea.QuitMsg{}, r.Pressed("q"))
		assert.Equal(t, tea.QuitMsg{}, r.Pressed("ctrl+c"))
	})
}

// TestViewDrawsTheFrame covers View using the alternate screen and filling the window height.
//
// View titles the window after the current track, or gofi when idle.
func TestViewDrawsTheFrame(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")

		v := r.Screen().View()
		assert.True(t, v.AltScreen)
		assert.Equal(t, "Dissolved Girl · gofi", v.WindowTitle)
		assert.Contains(t, ansi.Strip(v.Content), "UP NEXT")
		assert.Equal(t, 12, strings.Count(v.Content, "\n")+1)

		r.Send(live.StateMsg(playback.State{}))
		assert.Equal(t, "gofi", r.Screen().View().WindowTitle)

		hostile := playback.State{
			Queue:   []queue.Entry{{Item: queue.Item{Title: "Angel\a\x1b]52;c;cm0gLXJm\a"}, ID: 1}},
			Current: 1, Status: playback.StatusPlaying,
		}
		r.Send(live.StateMsg(hostile))
		assert.Equal(t, "Angel  ]52;c;cm0gLXJm  · gofi", r.Screen().View().WindowTitle,
			"a title that would write the clipboard reaches the terminal as text")
	})
}

// TestViewShowsTheCursor covers the terminal's cursor. It is hidden while no input has focus. In
// the search input, it is a blinking bar in the accent at the caret, which moves on as text is
// typed.
func TestViewShowsTheCursor(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		assert.Nil(t, r.Screen().View().Cursor, "no input has focus")

		r.Press("/")

		cursor := r.Screen().View().Cursor
		require.NotNil(t, cursor, "the search input has focus")
		assert.Equal(t, tea.CursorBar, cursor.Shape)
		assert.True(t, cursor.Blink)
		assert.Equal(t, designtest.Palette(t).Theme.Color(theme.Accent), cursor.Color)
		assert.Equal(t, 0, cursor.Y)

		at := cursor.X

		r.Type("ab")
		assert.Equal(t, at+2, r.Screen().View().Cursor.X, "the cursor follows the typed text")

		r.Press(keymap.Esc)
		assert.Nil(t, r.Screen().View().Cursor, "the search stopped")
	})
}

// TestAppearance covers auto following the terminal background and a forced appearance ignoring it.
//
// An unknown theme falls back to gofi.
//
// The appearance shows as the ground of the frame, which the first cell of the mini player's bottom
// row reads.
func TestAppearance(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ground := func(r *rig.Rig) string {
			t.Helper()

			rows := r.Rows()

			return designtest.CellStyle(t, rows[len(rows)-1], 0)
		}

		auto := newTestModel(t, "auto")
		assert.NotNil(t, auto.Screen().Init(), "auto asks the terminal for its background")

		dark := ground(auto)
		auto.Send(tea.BackgroundColorMsg{Color: color.White})
		assert.NotEqual(t, dark, ground(auto), "a light terminal gets the light variant")

		forced := newTestModel(t, "light")
		assert.Equal(t, designtest.RunCmds(pointerProbe), designtest.RunCmds(forced.Screen().Init()),
			"only the pointer probe")
		forced.Send(tea.BackgroundColorMsg{Color: color.Black})
		assert.NotEqual(t, dark, ground(forced), "a forced appearance ignores the terminal")

		unknown := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.ThemeKey: "vaporwave"}, Options: nil, Sources: []source.Connection{},
		})
		unknown.Size(37, 12)
		unknown.Send(live.StateMsg(designtest.State()))
		assert.Equal(t, dark, ground(unknown), "an unknown theme falls back to gofi")
		assert.Equal(t, newTestModel(t, "dark").Rows(), unknown.Rows(), "the whole frame draws in gofi")
	})
}

// TestInitCountsOnce covers a model that opens again, such as on another terminal, in a forced
// appearance.
//
// The first start counts the local files, and a start after it only asks the terminal about the
// pointer again.
func TestInitCountsOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		require.NotNil(t, r.Screen().Init(), "the first start counts the local files")
		assert.Equal(t, designtest.RunCmds(pointerProbe), designtest.RunCmds(r.Screen().Init()),
			"a start after the first counts nothing again")
	})
}

// TestInitAsksWhilePreviewing covers a model that opens again while the Settings view previews an
// appearance other than the one stored in the settings.
//
// The screen shows "auto" and the settings now store "dark", such as after a change made elsewhere
// while the view is open. The model requests the terminal's background again, since the screen
// follows it.
func TestInitAsksWhilePreviewing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{
			Settings: map[string]string{settings.AppearanceKey: theme.ModeAuto}, Options: nil, Sources: nil,
		})
		require.NotNil(t, r.Screen().Init(), "the first start asks for the background")

		r.Size(120, 36)
		r.Press(keymap.Settings)
		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: theme.FallbackFamily, Mode: theme.ModeDark}})

		assert.NotNil(t, r.Screen().Init(), "the screen still shows auto, so the model asks again")
	})
}

// TestStateReloadsStations covers a snapshot whose station says something new about its stream
// loading the Radio view's stations again, which shows the details it filled in.
//
// A snapshot that changes nothing there loads nothing.
//
// The station's genre changes in the stations library between the snapshots and the Radio view
// shows it only once it loads again.
func TestStateReloadsStations(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newTestModel(t, "dark")
		kept := stations.NewLibrary(r.Session.Store)
		st := radio.ScreenPlayback()

		_, err := kept.AddStation(t.Context(), "Groove Salad", radio.RadioStream, stations.Details{})
		require.NoError(t, err)

		r.Size(120, 36)
		r.Press(panelview.TabRadio.Key())
		require.Contains(t, r.Frame(), "Groove Salad")

		regenre := func(genre string) {
			t.Helper()

			_, err := kept.UpdateStation(t.Context(), "Groove Salad", stations.Change{
				Name: "Groove Salad", URL: radio.RadioStream, Genre: genre, Country: "",
			})
			require.NoError(t, err)
		}

		regenre("Downtempo")
		require.NotContains(t, r.Frame(), "Downtempo")

		r.Send(live.StateMsg(st))
		assert.Contains(t, r.Frame(), "Downtempo", "the stations load again")

		regenre("Chillout")
		r.Send(live.StateMsg(st))
		assert.NotContains(t, r.Frame(), "Chillout", "the same snapshot loads nothing")
	})
}
