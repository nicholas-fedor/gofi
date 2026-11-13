// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestSourcesClick covers clicks on the view's zones:
//   - a click on a card focuses it.
//   - a click on a card's button focuses the card and presses the button.
//   - the zones that are not the view's are left to the caller.
func TestSourcesClick(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.Click(CardZone{Index: 2})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.Cursor())

	cmd, ok = s.Click(ButtonZone{Label: caption.SignInCopy, Index: 3})
	assert.True(t, ok)
	require.NotNil(t, cmd)
	assertSignIn(t, accounts.PlexKey, cmd())
	assert.Equal(t, 3, s.Cursor(), "the click focuses the card")

	cmd, ok = s.Click(ButtonZone{Label: caption.TestCopy, Index: 1})
	assert.True(t, ok)
	landed(t, s, cmd)
	assert.Equal(t, 1, server.Tests)

	_, ok = s.Click("elsewhere")
	assert.False(t, ok)
}

// TestSourcesRemoveClick covers the remove dialog's buttons. Cancel closes it and Remove removes
// the source. A click on either while the dialog is closed does nothing.
func TestSourcesRemoveClick(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Click(RemoveZone{Confirm: true})
	assert.True(t, ok)
	assert.Nil(t, cmd, "no dialog, no removal")

	s.cursor = 2
	_, _ = s.Key(keymap.Remove, "")

	cmd, ok = s.Click(RemoveZone{Confirm: false})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, s.Removing(), "Cancel closes the dialog")

	_, _ = s.Key(keymap.Remove, "")

	cmd, _ = s.Click(RemoveZone{Confirm: true})
	landed(t, s, cmd)
	assert.Equal(t, []string{designtest.ServerKey}, admin.Removed)
}

// TestSourcesDoubleClickAndScroll covers a double-click on a card focusing it and pressing the
// button enter presses, and the wheel over a card moving between the cards. Zones that are not
// cards are left to the caller.
func TestSourcesDoubleClickAndScroll(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.DoubleClick(CardZone{Index: 1})
	assert.True(t, ok)
	landed(t, s, cmd)
	assert.Equal(t, 1, s.Cursor())
	assert.Equal(t, 1, server.Tests, "a double-click tests the server")

	cmd, ok = s.Scroll(CardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.Cursor())

	_, ok = s.DoubleClick(ButtonZone{Label: caption.TestCopy, Index: 1})
	assert.False(t, ok)

	_, ok = s.Scroll(RemoveZone{Confirm: true}, keymap.Up)
	assert.False(t, ok)
}

// TestSourcesMenuPointer covers the pointer while the add source menu or the remove dialog shows:
//   - the Add source button opens the menu.
//   - a click in the menu's box keeps it open, and the wheel over it moves its cursor.
//   - the wheel and a double-click elsewhere do nothing, and a click elsewhere closes it.
//   - a click on an entry asks for its kind's add flow.
//   - while the remove dialog shows, a click outside it, the wheel and a double-click do nothing.
func TestSourcesMenuPointer(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	_, ok := s.Click(AddZone{})
	require.True(t, ok)
	require.True(t, s.MenuOpen())

	cmd, ok := s.Click(menu.BoxZone{})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.True(t, s.MenuOpen(), "a click in the box keeps the menu")

	_, ok = s.Scroll(KindZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.adding.cursor)

	_, ok = s.Scroll(CardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.adding.cursor, "the wheel elsewhere leaves the menu alone")

	cmd, ok = s.DoubleClick(CardZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = s.Click(nil)
	assert.True(t, ok)
	assert.False(t, s.MenuOpen(), "a click elsewhere closes the menu")

	s.OpenMenu()

	cmd, ok = s.Click(KindZone{Index: 2})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.AddSourceMsg{Kind: boardKinds()[2].Name}, cmd())
	assert.False(t, s.MenuOpen())

	s.cursor = 1
	s.ask()
	require.True(t, s.Removing())
	assert.True(t, s.Menu())

	cmd, ok = s.Click(CardZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.cursor, "a click outside the dialog does nothing")

	_, ok = s.Scroll(CardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.cursor)
	assert.True(t, s.Removing())
}

// TestSourcesResize covers a panel with no room closing the add source menu, and one with room
// keeping it.
func TestSourcesResize(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))
	s.OpenMenu()

	assert.Nil(t, s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}))
	assert.True(t, s.MenuOpen())

	assert.Nil(t, s.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}))
	assert.False(t, s.MenuOpen())
}
