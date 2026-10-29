// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestSourcesClick covers clicks on the view's zones:
//   - a click on a card focuses it.
//   - a click on a card's button focuses the card and presses the button.
//   - the zones that are not the view's are left to the caller.
func TestSourcesClick(t *testing.T) {
	t.Parallel()

	server := &designtest.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.Click(CardZone{Index: 2})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.Cursor())

	cmd, ok = s.Click(ButtonZone{Label: signin.SignInCopy, Index: 3})
	assert.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, signin.AgainMsg{Key: designtest.PlexKey}, cmd())
	assert.Equal(t, 3, s.Cursor(), "the click focuses the card")

	cmd, ok = s.Click(ButtonZone{Label: signin.TestCopy, Index: 1})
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

	s, _, admin, _ := newTestState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Click(RemoveZone{Confirm: true})
	assert.True(t, ok)
	assert.Nil(t, cmd, "no dialog, no removal")

	s.cursor = 2
	_, _ = s.Key(removeSourceKey)

	cmd, ok = s.Click(RemoveZone{Confirm: false})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, s.Removing(), "Cancel closes the dialog")

	_, _ = s.Key(removeSourceKey)

	cmd, _ = s.Click(RemoveZone{Confirm: true})
	landed(t, s, cmd)
	assert.Equal(t, []string{designtest.ServerKey}, admin.Removed)
}

// TestSourcesDoubleClickAndScroll covers a double-click on a card focusing it and pressing the
// button enter presses, and the wheel over a card moving between the cards. Zones that are not
// cards are left to the caller.
func TestSourcesDoubleClickAndScroll(t *testing.T) {
	t.Parallel()

	server := &designtest.TestedServer{Err: nil, Tests: 0}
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

	_, ok = s.DoubleClick(ButtonZone{Label: signin.TestCopy, Index: 1})
	assert.False(t, ok)

	_, ok = s.Scroll(RemoveZone{Confirm: true}, keymap.Up)
	assert.False(t, ok)
}
