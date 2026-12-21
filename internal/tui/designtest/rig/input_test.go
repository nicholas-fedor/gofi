// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestKeyPress covers each kind of key name reading back as itself. The names are of keys that type
// text, named keys, space, and keys pressed with ctrl or shift.
//
// A name of more than one character that belongs to no key, alone or after a modifier, gives no
// press.
func TestKeyPress(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"a", "?", "G", "é", "enter", "esc", "tab", "backspace", "delete", "up", "down", "left", "right", "home",
		"end", "pgup", "pgdown", "space", "ctrl+r", "ctrl+s", "shift+q", "shift+left", "shift+tab",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			press, ok := keyPress(name)
			assert.True(t, ok)
			assert.Equal(t, name, press.String())
		})
	}

	for _, name := range []string{"", "del", "ctrl+del", "shift+"} {
		t.Run("unknown "+name, func(t *testing.T) {
			t.Parallel()

			_, ok := keyPress(name)
			assert.False(t, ok)
		})
	}
}

// TestClick covers clicks timed by the bubble's clock. A click on an entry of the mini player's up
// next list pairs with the click before it as a double-click, which plays the entry, when no sleep
// separates them, but not a second apart.
func TestClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		st := designtest.State()
		col, row := r.Cell("Black Milk")

		r.Click(col, row)
		time.Sleep(time.Second)
		r.Click(col, row)

		r.Ctrl.AssertNotCalled(t, "Jump", mock.Anything, mock.Anything)

		r.Ctrl.EXPECT().Jump(mock.Anything, st.Queue[2].ID).Return(nil).Once()
		r.Click(col, row)
	})
}

// TestClickAlone covers a click a second after the last step.
//
// It never pairs with the click before it, so two clicks on an entry of the mini player's up next
// list play nothing. A click with no sleep after it pairs with it and plays the entry.
func TestClickAlone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		st := designtest.State()
		col, row := r.Cell("Black Milk")

		r.Click(col, row)
		r.ClickAlone(col, row)

		r.Ctrl.AssertNotCalled(t, "Jump", mock.Anything, mock.Anything)

		r.Ctrl.EXPECT().Jump(mock.Anything, st.Queue[2].ID).Return(nil).Once()
		r.Click(col, row)
	})
}

// TestClickText covers a click on the first cell of a text.
//
// That happens a second after the last step. Clicking an entry of the mini player's up next list
// that way twice plays nothing, and a click on the entry's first cell with no sleep after them
// plays it.
func TestClickText(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		st := designtest.State()

		r.ClickText("Black Milk")
		r.ClickText("Black Milk")

		r.Ctrl.AssertNotCalled(t, "Jump", mock.Anything, mock.Anything)

		r.Ctrl.EXPECT().Jump(mock.Anything, st.Queue[2].ID).Return(nil).Once()
		r.Click(r.Cell("Black Milk"))
	})
}

// TestDoubleClick covers a double-click on an entry of the mini player's up next list, which plays
// the entry once. Its first click comes a second after the click before it, so it pairs with only
// its own second click.
func TestDoubleClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		st := designtest.State()
		col, row := r.Cell("Black Milk")

		r.Click(col, row)

		r.Ctrl.EXPECT().Jump(mock.Anything, st.Queue[2].ID).Return(nil).Once()
		r.DoubleClick(col, row)
	})
}

// TestWheel covers the wheel over the volume of the full layout's player. A step up raises it by
// one point, from the design state's 72% to 73%.
func TestWheel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.State()))

		col, row := r.Cell("♪ 72%")

		r.Ctrl.EXPECT().SetVolume(mock.Anything, designtest.VolumeNear(0.73)).Return(nil).Once()
		r.Wheel(col, row, tea.MouseWheelUp)
	})
}

// errToggle fails the controller's toggle.
var errToggle = errors.New("fake: toggle refused")

// TestPressed covers a key's message read without the TUI taking it.
//
// Space asks the controller to toggle. A refused toggle delivers a message, which the frame does
// not show, since the TUI is not handed it. A toggle that succeeds delivers none.
func TestPressed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := miniRig(t)
		before := r.Frame()

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(errToggle).Once()
		assert.NotNil(t, r.Pressed(keymap.Space))
		assert.Equal(t, before, r.Frame(), "the TUI is not handed the message")

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		assert.Nil(t, r.Pressed(keymap.Space))
	})
}

// TestPress covers keys driving the TUI. The help key opens the help overlay over the frame and
// closes it again, and the space key calls the controller to play or pause.
func TestPress(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.HistoryState()))

		require.NotContains(t, r.Frame(), "Keyboard shortcuts")

		r.Press(keymap.Help)
		assert.Contains(t, r.Frame(), "Keyboard shortcuts")

		r.Press(keymap.Help)
		assert.NotContains(t, r.Frame(), "Keyboard shortcuts")

		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
		r.Press(keymap.Space)
	})
}

// TestType covers typing into the search box. The box shows each key as it is typed, and the last
// key's command is the debounce that runs the search. No text types nothing and starts no command.
func TestType(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := New(t, &Config{})
		r.Size(120, 36)
		r.Press("/")

		cmd := r.Type("bo")
		assert.Contains(t, r.Lines()[0], "/ bo")
		require.NotNil(t, cmd, "the last key starts the debounce")

		assert.Nil(t, r.Type(""), "no key starts no command")
	})
}
