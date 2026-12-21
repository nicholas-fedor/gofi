// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawPickerMenu covers the menu on a short pane. It shows below the picker when there is no
// room above it, and scrolled to the cursor when the pane is too short for every entry.
func TestDrawPickerMenu(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(40, 6, pal.Base)
	pane := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 6}
	line := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 1}

	open := &PickerMenu{
		Edit: nil,
		Rows: []PickerRow{
			{Name: "System default", Value: "", Custom: false},
			{Name: "Alacritty", Value: "a", Custom: false},
			{Name: "Ghostty", Value: "g", Custom: false},
			{Name: "kitty", Value: "k", Custom: false},
			{Name: "Custom command…", Value: "", Custom: true},
		},
		Key: settings.TerminalKey, Width: PickerWidth, Cursor: 3, Chosen: 0, Ruled: true,
	}

	drawPickerMenu(cv, &pane, &line, open, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "kitty")
	assert.NotContains(t, plain, "System default", "the entries scroll to the cursor")
	assert.True(t, strings.HasPrefix(strings.Split(plain, "\n")[0], strings.Repeat(" ", 10)), "the menu ends at the picker")
}

// TestDrawField covers a text setting's field as it draws.
//
// In focus, it has the caret after its text and the focus line under it. Otherwise it shows its
// text on the input fill. It is as wide as a picker and ends at the column it is given.
func TestDrawField(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	input := form.NewInput("foot")

	edited := canvas.New(PickerWidth, 2, pal.Base)
	assert.Equal(t, 0, drawField(edited, PickerWidth, 0, &Value{
		Mark: "", Text: "", Input: &input, Menu: nil, Pills: nil, Buttons: nil, MarkTone: theme.Text,
		Tone: theme.Text, Chosen: 0, Width: 0, Kind: ValueField,
	}, pal))

	plain := strings.Split(designtest.CaretPlain(edited), "\n")
	assert.Contains(t, plain[0], "foot"+designtest.CaretMark)
	assert.Equal(t, strings.Repeat(style.GlyphUnderline, PickerWidth), plain[1])

	shown := canvas.New(PickerWidth, 1, pal.Base)
	assert.Equal(t, 0, drawField(shown, PickerWidth, 0, &Value{
		Mark: "", Text: "konsole -e", Input: nil, Menu: nil, Pills: nil, Buttons: nil, MarkTone: theme.Text,
		Tone: theme.Text, Chosen: 0, Width: 0, Kind: ValueField,
	}, pal))
	assert.Equal(t, " konsole -e", strings.TrimRight(shown.Plain(), " "))
}
