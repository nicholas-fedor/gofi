// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSourcesKeyMoves covers the list keys moving the focus between the cards and staying on
// the list at either end. Keys the view does not use are left to the caller.
func TestSourcesKeyMoves(t *testing.T) {
	t.Parallel()

	// tests lists each run of keys with the card it focuses.
	tests := []struct {
		// name names the case.
		name string
		// keys are the keys pressed, in order.
		keys []string
		// want is the focused card.
		want int
	}{
		{name: "down", keys: []string{"j", "down"}, want: 2},
		{name: "up stops at the top", keys: []string{"j", "k", "up"}, want: 0},
		{name: "end", keys: []string{"G"}, want: 3},
		{name: "past the end", keys: []string{"end", "j", "pgdown"}, want: 3},
		{name: "home", keys: []string{"G", "g"}, want: 0},
		{name: "page up", keys: []string{"G", "pgup"}, want: 0},
		{name: "home key", keys: []string{"G", "home"}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

			for _, key := range tt.keys {
				cmd, ok := s.Key(key, "")
				require.True(t, ok)
				assert.Nil(t, cmd)
			}

			assert.Equal(t, tt.want, s.cursor)
		})
	}

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Key("q", "")
	assert.False(t, ok, "q is the caller's")
	assert.Nil(t, cmd)
}

// TestSourcesKeyAdd covers n opening the add source menu, from any card, which then takes the keys,
// and enter asking for the add flow of the kind under its cursor.
func TestSourcesKeyAdd(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Key(keymap.New, "")
	require.True(t, ok)
	assert.Nil(t, cmd)
	require.True(t, s.menuOpen())
	assert.True(t, s.Menu())

	cmd, ok = s.Key(keymap.Enter, "")
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.AddSourceMsg{Kind: boardKinds()[0].Name}, cmd())
}

// TestHelp covers the SOURCES group the help overlay names, the view keys in the order of the
// panel's key line, each standing for its own key press.
func TestHelp(t *testing.T) {
	t.Parallel()

	group := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0})).Help()

	assert.Equal(t, helpTitle, group.Title)
	assert.Equal(t, []keymap.Entry{
		{Caps: "n", Text: "add", Keys: []string{"n"}},
		{Caps: "e", Text: "edit", Keys: []string{"e"}},
		{Caps: "t", Text: "test", Keys: []string{"t"}},
		{Caps: "i", Text: "in search", Keys: []string{"i"}},
		{Caps: "x", Text: "remove", Keys: []string{"x"}},
	}, group.Entries)
}

// TestSourcesRemoveDialog covers the remove dialog:
//   - x opens it on a server but not on the local files.
//   - it takes every key but ctrl+c.
//   - n and esc close it without removing.
func TestSourcesRemoveDialog(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	_, ok := s.Key(keymap.Remove, "")
	require.True(t, ok)
	assert.False(t, s.removeOpen(), "the local files cannot be removed")

	for _, closer := range []string{keymap.Cancel, keymap.Esc} {
		s.cursor = 2

		_, ok = s.Key(keymap.Remove, "")
		require.True(t, ok)
		require.Equal(t, designtest.ServerKey, s.removing)
		assert.True(t, s.removeOpen())

		for _, key := range []string{"j", "t", "i", "q"} {
			cmd, taken := s.Key(key, "")
			assert.True(t, taken, "the dialog takes %s", key)
			assert.Nil(t, cmd)
		}

		assert.Equal(t, 2, s.cursor, "the cards wait for the dialog")

		cmd, taken := s.Key(keymap.Quit, "")
		assert.False(t, taken, "ctrl+c still quits")
		assert.Nil(t, cmd)

		cmd, taken = s.Key(closer, "")
		assert.True(t, taken)
		assert.Nil(t, cmd)
		assert.Empty(t, s.removing)
	}

	assert.Empty(t, admin.Removed)

	var none *State

	assert.False(t, none.removeOpen(), "a view not built yet shows no dialog")
}

// TestHolds covers the zones the remove dialog keeps the clicks for, which are its box and its
// buttons, and no other.
func TestHolds(t *testing.T) {
	t.Parallel()

	assert.True(t, holds(box.Zone{}))
	assert.True(t, holds(removeZone{Confirm: true}))
	assert.False(t, holds(cardZone{Index: 0}))
	assert.False(t, holds(nil))
}

// TestMenuKeys covers the keys of the open add source menu:
//   - the movement keys move its cursor within the five kinds.
//   - other keys wait for it.
//   - enter closes it and asks for the add flow of the kind under it.
//   - esc and n close it.
//   - q quits.
func TestMenuKeys(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	var none *State

	assert.False(t, none.menuOpen(), "a view not built yet shows no menu")
	none.closeMenu()

	s.OpenMenu()
	require.True(t, s.menuOpen())
	assert.Equal(t, 0, s.adding.cursor, "the menu opens on Jellyfin")

	for _, step := range []struct {
		key  string
		want int
	}{
		{key: "j", want: 1},
		{key: keymap.Down, want: 2},
		{key: "j", want: 3},
		{key: "j", want: 4},
		{key: "j", want: 4},
		{key: "k", want: 3},
		{key: keymap.Up, want: 2},
		{key: "x", want: 2},
	} {
		assert.Nil(t, s.menuKey(step.key))
		assert.Equal(t, step.want, s.adding.cursor, "after %q", step.key)
		assert.True(t, s.menuOpen(), "the menu stays open after %q", step.key)
	}

	assert.False(t, s.removeOpen(), "x waits for the menu rather than asking to remove a source")

	assert.Equal(t, ask.AddSourceMsg{Kind: accounts.KindPlex}, s.menuKey(keymap.Enter)())
	assert.False(t, s.menuOpen(), "enter closes the menu")

	for _, closer := range []string{keymap.Esc, keymap.New} {
		s.OpenMenu()

		assert.Nil(t, s.menuKey(closer))
		assert.False(t, s.menuOpen(), "%s closes the menu", closer)
	}

	s.OpenMenu()

	cmd := s.menuKey("q")
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "q quits from the menu")

	assert.Equal(t, ask.AddSourceMsg{Kind: accounts.KindYouTube}, s.menuClick(kindZone{Index: 4})())
	assert.False(t, s.menuOpen())

	s.OpenMenu()
	s.closeMenu()
	assert.False(t, s.menuOpen())
}

// TestDrawAddMenuNarrow covers the add source menu in a panel too narrow for it, which stays inside
// the panel's border with its names cut short, and a closed menu, which draws nothing.
func TestDrawAddMenuNarrow(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 8}
	cv := canvas.New(area.Width, area.Height, pal.Base)

	drawAddMenu(cv, &area, &addMenu{cursor: 1, open: false}, boardKinds(), pal)
	assert.Equal(t, strings.Repeat(" ", area.Width), strings.Split(cv.Plain(), "\n")[1], "a closed menu draws nothing")

	drawAddMenu(cv, &area, &addMenu{cursor: 1, open: true}, boardKinds(), pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, " ╭────────────────╮ ", rows[1])
	assert.Equal(t, " │ Navidrome / S… │ ", rows[3])
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(3, 3))
}
