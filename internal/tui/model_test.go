// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// errRefused is the error the mock controller returns to test error handling.
var errRefused = errors.New("refused")

// volumeNear matches a volume within floating-point rounding of want, since the model adds and
// subtracts volume steps.
//
// Parameters:
//   - want: the expected volume.
//
// Returns:
//   - any: a mock argument matcher.
func volumeNear(want float64) any {
	return mock.MatchedBy(func(v float64) bool { return math.Abs(v-want) < 1e-9 })
}

// newTestModel builds a 37x12 model showing the design state, driven by a mock controller with
// no expectations set.
//
// Parameters:
//   - t: the test.
//   - appearance: the appearance setting: auto, dark or light.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func newTestModel(t *testing.T, appearance string) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed:     nil,
		Themes:     themes,
		Theme:      "gofi",
		Appearance: appearance,
		Log:        zerolog.Nop(),
	})

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})

	st := designtest.State()
	m.Update(live.StateMsg(st))

	return m, ctrl
}

// press sends a key and runs the command it returns, returning the resulting message.
func press(t *testing.T, m *Model, key tea.KeyPressMsg) tea.Msg {
	t.Helper()

	_, cmd := m.Update(key)
	if cmd == nil {
		return nil
	}

	return cmd()
}

// keyRune builds the key press for a printable rune.
func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// tabPress builds the key press that opens a tab.
func tabPress(each tab) tea.KeyPressMsg {
	return keyRune([]rune(each.key())[0])
}

// TestKeysDriveTheController covers each playback key calling the controller, in order, with
// the argument the design state implies.
func TestKeysDriveTheController(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")

	mock.InOrder(
		ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Next(mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Prev(mock.Anything).Return(nil).Once(),
		ctrl.EXPECT().Seek(mock.Anything, designtest.MinSec(2, 12)).Return(nil).Once(),
		ctrl.EXPECT().Seek(mock.Anything, designtest.MinSec(1, 37)).Return(nil).Once(),
		ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.77)).Return(nil).Once(),
		ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.67)).Return(nil).Once(),
		ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once(),
	)

	keys := []tea.KeyPressMsg{
		{Code: tea.KeySpace},
		keyRune('n'),
		keyRune('p'),
		{Code: tea.KeyRight},
		{Code: tea.KeyLeft, Mod: tea.ModShift},
		keyRune('+'),
		keyRune('-'),
		keyRune('s'),
		keyRune('r'),
	}

	for _, k := range keys {
		press(t, m, k)
	}
}

// TestSeekDoesNotGoBelowZero covers a backward seek near the start clamping to zero.
func TestSeekDoesNotGoBelowZero(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")
	m.state.Position = 2 * time.Second

	ctrl.EXPECT().Seek(mock.Anything, time.Duration(0)).Return(nil).Once()

	press(t, m, tea.KeyPressMsg{Code: tea.KeyLeft})
}

// TestMuteRestoresVolume covers mute silencing output and a second mute restoring the volume
// from before it.
func TestMuteRestoresVolume(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")

	mock.InOrder(
		ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0)).Return(nil).Once(),
		ctrl.EXPECT().SetVolume(mock.Anything, volumeNear(0.72)).Return(nil).Once(),
	)

	press(t, m, keyRune('m'))
	m.state.Volume = 0
	press(t, m, keyRune('m'))
}

// TestCursorAndJump covers the list movement keys and their bounds, and enter jumping to the entry
// under the cursor. A shorter queue clamps the cursor, and enter does nothing on an empty queue.
func TestCursorAndJump(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")

	press(t, m, keyRune('j'))
	press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	press(t, m, keyRune('k'))
	assert.Equal(t, 1, m.view.cursor)

	press(t, m, keyRune('G'))
	assert.Equal(t, 11, m.view.cursor, "twelve entries follow the current one")

	press(t, m, keyRune('j'))
	assert.Equal(t, 11, m.view.cursor, "the cursor stops at the end")

	press(t, m, keyRune('g'))
	press(t, m, tea.KeyPressMsg{Code: tea.KeyUp})
	assert.Equal(t, 0, m.view.cursor)

	// Enter plays the first up next entry.
	ctrl.EXPECT().Jump(mock.Anything, uint64(2)).Return(nil).Once()
	press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	short := designtest.State()
	short.Queue = short.Queue[:3]

	m.view.cursor = 5
	m.Update(live.StateMsg(short))
	assert.Equal(t, 1, m.view.cursor, "a shorter queue clamps the cursor")

	empty := playback.State{}
	m.Update(live.StateMsg(empty))
	assert.Nil(t, press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}))
}

// TestQuitAndErrors covers a controller error coming back as an errMsg the model absorbs, and
// q and ctrl+c quitting.
func TestQuitAndErrors(t *testing.T) {
	t.Parallel()

	m, ctrl := newTestModel(t, "dark")
	ctrl.EXPECT().Next(mock.Anything).Return(errRefused).Once()

	msg := press(t, m, keyRune('n'))
	assert.Equal(t, errMsg{err: errRefused}, msg)

	_, cmd := m.Update(msg)
	assert.Nil(t, cmd)

	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))
	assert.Equal(t, tea.QuitMsg{}, press(t, m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}))
}

// TestViewDrawsTheFrame covers View using the alternate screen and filling the window height. View
// titles the window after the current track, or gofi when idle.
func TestViewDrawsTheFrame(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	v := m.View()
	assert.True(t, v.AltScreen)
	assert.Equal(t, "Dissolved Girl · gofi", v.WindowTitle)
	assert.Contains(t, ansi.Strip(v.Content), "UP NEXT")
	assert.Equal(t, 12, strings.Count(v.Content, "\n")+1)

	m.Update(live.StateMsg(playback.State{}))
	assert.Equal(t, "gofi", m.View().WindowTitle)

	hostile := playback.State{
		Queue:   []queue.Entry{{Item: queue.Item{Title: "Angel\a\x1b]52;c;cm0gLXJm\a"}, ID: 1}},
		Current: 1, Status: playback.StatusPlaying,
	}
	m.Update(live.StateMsg(hostile))
	assert.Equal(t, "Angel  ]52;c;cm0gLXJm  · gofi", m.View().WindowTitle,
		"a title that would write the clipboard reaches the terminal as text")
}

// TestAppearance covers auto following the terminal background and a forced appearance ignoring it.
// An unknown theme falls back to gofi.
func TestAppearance(t *testing.T) {
	t.Parallel()

	auto, _ := newTestModel(t, "auto")
	assert.NotNil(t, auto.Init(), "auto asks the terminal for its background")

	dark := auto.palette.Base.BG
	auto.Update(tea.BackgroundColorMsg{Color: color.White})
	assert.NotEqual(t, dark, auto.palette.Base.BG, "a light terminal gets the light variant")

	forced, _ := newTestModel(t, "light")
	assert.Nil(t, forced.Init())
	forced.Update(tea.BackgroundColorMsg{Color: color.Black})
	assert.NotEqual(t, dark, forced.palette.Base.BG, "a forced appearance ignores the terminal")

	unknown := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed:     nil,
		Themes:     auto.opts.Themes,
		Theme:      "vaporwave",
		Appearance: "dark",
		Log:        zerolog.Nop(),
	})
	assert.Equal(t, dark, unknown.palette.Base.BG, "an unknown theme falls back to gofi")
}

// TestStateReloadsStations covers a snapshot whose station says something new about its stream
// loading the Radio view's stations again, so the details it filled in show. A snapshot that
// changes nothing there loads nothing.
func TestStateReloadsStations(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	st := radioScreenPlayback()

	drain(t, m, m.view.radio.Load())

	cmd := m.setState(&st)
	require.NotNil(t, cmd)

	_, ok := m.view.radio.Update(cmd())
	assert.True(t, ok, "the stations load again")

	assert.Nil(t, m.setState(&st), "the same snapshot loads nothing")
}

// TestNextRepeat covers the repeat cycle off, all, one and an unknown mode resetting to off.
func TestNextRepeat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, queue.RepeatAll, nextRepeat(queue.RepeatOff))
	assert.Equal(t, queue.RepeatOne, nextRepeat(queue.RepeatAll))
	assert.Equal(t, queue.RepeatOff, nextRepeat(queue.RepeatOne))
	assert.Equal(t, queue.RepeatOff, nextRepeat(queue.Repeat(9)))
}
