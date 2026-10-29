// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestMenuKeys covers the keys of the open add source menu:
//   - the movement keys move its cursor within the five kinds.
//   - other keys wait for it.
//   - enter closes it and picks the kind under it.
//   - esc and n close it.
//   - q quits.
func TestMenuKeys(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

	var none *State

	assert.False(t, none.MenuOpen(), "a view not built yet shows no menu")
	none.CloseMenu()

	s.OpenMenu()
	require.True(t, s.MenuOpen())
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
		cmd, kind := s.MenuKey(step.key)
		assert.Nil(t, cmd)
		assert.Empty(t, kind)
		assert.Equal(t, step.want, s.adding.cursor, "after %q", step.key)
		assert.True(t, s.MenuOpen(), "the menu stays open after %q", step.key)
	}

	assert.False(t, s.Removing(), "x waits for the menu rather than asking to remove a source")

	_, kind := s.MenuKey(keymap.Enter)
	assert.Equal(t, accounts.KindPlex, kind)
	assert.False(t, s.MenuOpen(), "enter closes the menu")

	for _, closer := range []string{keymap.Esc, addSourceKey} {
		s.OpenMenu()

		_, kind = s.MenuKey(closer)
		assert.Empty(t, kind)
		assert.False(t, s.MenuOpen(), "%s closes the menu", closer)
	}

	s.OpenMenu()

	cmd, _ := s.MenuKey("q")
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd(), "q quits from the menu")

	assert.Equal(t, accounts.KindYouTube, s.PickKind(4))
	assert.False(t, s.MenuOpen())

	s.OpenMenu()
	s.CloseMenu()
	assert.False(t, s.MenuOpen())
}

// TestDrawAddMenuNarrow covers the add source menu in a panel too narrow for it: the menu stays
// inside the panel's border with its names cut short, and a closed menu draws nothing.
func TestDrawAddMenuNarrow(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 8}
	cv := canvas.New(panel.Width, panel.Height, pal.Base)

	drawAddMenu(cv, &panel, &addMenu{cursor: 1, open: false}, testLook().Zones, pal)
	assert.Equal(t, strings.Repeat(" ", panel.Width), strings.Split(cv.Plain(), "\n")[1], "a closed menu draws nothing")

	drawAddMenu(cv, &panel, &addMenu{cursor: 1, open: true}, testLook().Zones, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, " ╭────────────────╮ ", rows[1])
	assert.Equal(t, " │ Navidrome / S… │ ", rows[3])
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(3, 3))
}

// TestKindLabel covers the names the add source menu gives each kind.
func TestKindLabel(t *testing.T) {
	t.Parallel()

	labels := make([]string, 0, len(addKinds()))
	for _, kind := range addKinds() {
		labels = append(labels, kindLabel(kind))
	}

	assert.Equal(t, []string{"Jellyfin", subsonicKindCopy, "Plex", "SoundCloud", "YouTube"}, labels)
}
