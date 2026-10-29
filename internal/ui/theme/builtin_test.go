// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pickerRow is one row of the theme picker on the Settings › Appearance board.
type pickerRow struct {
	// name is the theme name.
	name string
	// appearance is the appearance the row shows: dark, light or auto.
	appearance string
}

// boardPickerRows are the theme picker rows of the Settings › Appearance board, top to bottom.
// The board shows a selection of the built-in themes, starting with the first three.
var boardPickerRows = []pickerRow{
	{name: "gofi Dark", appearance: "dark"},
	{name: "gofi Light", appearance: "light"},
	{name: "Terminal (ANSI)", appearance: "auto"},
	{name: "Catppuccin Mocha", appearance: "dark"},
	{name: "Catppuccin Latte", appearance: "light"},
	{name: "Tokyo Night", appearance: "dark"},
	{name: "Gruvbox Dark", appearance: "dark"},
	{name: "Nord", appearance: "dark"},
	{name: "Dracula", appearance: "dark"},
}

// TestBuiltinThemes covers the built-in theme set: its size, the gofi dark default first,
// the last theme, a known color and unique IDs.
func TestBuiltinThemes(t *testing.T) {
	t.Parallel()

	themes := builtins(t)
	require.Len(t, themes, 25, "24 generated themes and the Terminal theme")
	assert.Equal(t, "gofi-dark", themes[0].ID, "the logo palette is the default")
	assert.Equal(t, "gofi Dark", themes[0].Name)
	assert.Equal(t, Dark, themes[0].Appearance)
	assert.Equal(t, "one-light", themes[len(themes)-1].ID)

	bg, ok := themes[0].RGB(Background)
	require.True(t, ok)
	assert.Equal(t, "#0E1416", Hex(bg))

	seen := map[string]bool{}
	for _, th := range themes {
		assert.False(t, seen[th.ID], "duplicate %s", th.ID)
		seen[th.ID] = true
	}
}

// TestBuiltinFollowsAppearanceBoard covers Builtin listing the themes in the order the theme
// picker on the Settings › Appearance board shows them, with the same names and appearances.
// The Terminal theme comes third, right after gofi Light. Its appearance is auto. The board
// shows a selection of the themes, so its rows must appear in Builtin in order. Its first three
// rows must be Builtin's first three themes.
func TestBuiltinFollowsAppearanceBoard(t *testing.T) {
	t.Parallel()

	rows := boardPickerRows

	themes := builtins(t)
	listed := make([]pickerRow, 0, len(themes))

	for _, th := range themes {
		listed = append(listed, pickerRow{name: th.Name, appearance: th.Appearance.String()})
	}

	assert.Equal(t, rows[:3], listed[:3], "the board's first rows are the first themes")
	assert.Equal(t, TerminalID, themes[2].ID)

	next := 0

	for _, entry := range listed {
		if next < len(rows) && entry == rows[next] {
			next++
		}
	}

	assert.Equal(t, len(rows), next, "Builtin lists every board row, in board order")
}

// TestResolve covers Resolve picking the variant of a family for an appearance and keeping
// dark-only families dark. A single theme such as the Terminal theme resolves whatever the
// appearance. An unknown name is rejected with ErrUnknownTheme.
func TestResolve(t *testing.T) {
	t.Parallel()

	themes := builtins(t)

	// tests lists family names, the requested appearance and the theme ID Resolve picks.
	tests := []struct {
		name       string
		want       string
		appearance Appearance
	}{
		{name: "gofi", appearance: Dark, want: "gofi-dark"},
		{name: "gofi", appearance: Light, want: "gofi-light"},
		{name: "catppuccin", appearance: Light, want: "catppuccin-latte"},
		// A dark-only family stays dark.
		{name: "nord", appearance: Light, want: "nord"},
		{name: "rose-pine-moon", appearance: Light, want: "rose-pine-moon"},
		{name: TerminalID, appearance: Dark, want: TerminalID},
		{name: TerminalID, appearance: Light, want: TerminalID},
	}

	for _, tt := range tests {
		got, err := Resolve(themes, tt.name, tt.appearance)
		require.NoError(t, err, tt.name)
		assert.Equal(t, tt.want, got.ID, "%s %s", tt.name, tt.appearance)
	}

	_, err := Resolve(themes, "vaporwave", Dark)
	require.ErrorIs(t, err, ErrUnknownTheme)
}

// TestFamiliesReferenceBuiltins covers every family naming built-in themes of the right
// appearance for its dark and optional light variants.
func TestFamiliesReferenceBuiltins(t *testing.T) {
	t.Parallel()

	ids := map[string]Appearance{}
	for _, th := range builtins(t) {
		ids[th.ID] = th.Appearance
	}

	for _, family := range Families() {
		assert.Equal(t, Dark, ids[family.Dark], "%s dark variant", family.ID)

		if family.Light != "" {
			assert.Equal(t, Light, ids[family.Light], "%s light variant", family.ID)
		}
	}
}
