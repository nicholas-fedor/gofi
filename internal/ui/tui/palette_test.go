// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// sgrPattern matches one SGR escape sequence and captures its parameters.
var sgrPattern = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// TestTerminalPaletteKeepsANSIColors covers newPalette passing the Terminal theme's colors into
// the cell styles as they are: an ANSI color or nil for the terminal's default, never an RGB
// approximation.
func TestTerminalPaletteKeepsANSIColors(t *testing.T) {
	t.Parallel()

	pal := terminalPalette(t)

	// tests lists each palette style with the colors it holds.
	tests := []struct {
		// fg is the foreground color.
		fg color.Color
		// bg is the background color.
		bg color.Color
		// name names the style.
		name string
		// style is the palette style.
		style canvas.Style
	}{
		{name: "base", style: pal.base, fg: nil, bg: nil},
		{name: "muted", style: pal.muted, fg: nil, bg: nil},
		{name: "dim", style: pal.dim, fg: ansi.BrightBlack, bg: nil},
		{name: "accent", style: pal.accent, fg: ansi.Cyan, bg: nil},
		{name: "border", style: pal.border, fg: ansi.BrightBlack, bg: nil},
		{name: "success", style: pal.success, fg: ansi.Green, bg: nil},
		{name: "fill", style: pal.fill, fg: ansi.Cyan, bg: nil},
		{name: "track", style: pal.track, fg: ansi.BrightBlack, bg: nil},
		{name: "cursor", style: pal.cursorBold, fg: ansi.BrightWhite, bg: ansi.BrightBlack},
		{name: "art", style: pal.art, fg: nil, bg: ansi.BrightBlack},
		{name: "button", style: pal.style(theme.AccentFg, theme.Accent, true), fg: ansi.Black, bg: ansi.Cyan},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.fg, tt.style.FG)
			assert.Equal(t, tt.bg, tt.style.BG)
		})
	}
}

// TestTerminalFrameUsesBasicSGR covers a whole frame drawn with the Terminal theme, at 120x36
// with the design state, and again with the help overlay dimming it: every escape sequence uses
// only the basic SGR codes, with no 24-bit or 256-color code, so the frame takes on the
// terminal's own palette.
func TestTerminalFrameUsesBasicSGR(t *testing.T) {
	t.Parallel()

	m := terminalModel(t)
	frame := m.View().Content

	assertBasicSGR(t, frame)

	codes := sgrCodes(frame)
	for _, want := range []int{30, 36, 39, 46, 49, 90, 97, 100} {
		assert.Contains(t, codes, want, "the frame uses code %d", want)
	}

	press(t, m, keyRune('?'))
	require.True(t, m.view.help.open)

	dimmed := m.View().Content
	assert.Contains(t, ansi.Strip(dimmed), "Keyboard shortcuts")
	assertBasicSGR(t, dimmed)
}

// terminalModel builds a 120x36 model painted with the Terminal theme, showing the design state.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
func terminalModel(t *testing.T) *Model {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	m := NewModel(t.Context(), mocks.NewMockControls(t), &Options{
		Sources:    nil,
		Themes:     themes,
		Theme:      theme.TerminalID,
		Appearance: "light",
		Log:        zerolog.Nop(),
	})

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})

	st := designState()
	m.Update(stateMsg(st))

	return m
}

// assertBasicSGR fails the test for any SGR parameter outside the reset, the attributes the
// canvas draws, and the basic and default color codes.
//
// Parameters:
//   - t: the test.
//   - frame: the rendered frame.
func assertBasicSGR(t *testing.T, frame string) {
	t.Helper()

	// basic holds the reset, bold, italic and underline, the defaults, and the four ranges of
	// eight basic colors.
	basic := make([]int, 0, 6+4*8)
	basic = append(basic, 0, 1, 3, 4, 39, 49)

	for code := range 8 {
		basic = append(basic, 30+code, 40+code, 90+code, 100+code)
	}

	codes := sgrCodes(frame)
	require.NotEmpty(t, codes)

	for _, code := range codes {
		assert.Contains(t, basic, code, "SGR code %d is not a basic code", code)
	}

	assert.NotContains(t, codes, 38, "no extended foreground")
	assert.NotContains(t, codes, 48, "no extended background")
}

// sgrCodes returns every SGR parameter in frame, in order.
//
// Parameters:
//   - frame: the rendered frame.
//
// Returns:
//   - []int: the parameters of every SGR sequence, an empty parameter counting as 0.
func sgrCodes(frame string) []int {
	var codes []int

	for _, match := range sgrPattern.FindAllStringSubmatch(frame, -1) {
		for param := range strings.SplitSeq(match[1], ";") {
			code, err := strconv.Atoi(param)
			if err != nil {
				code = 0
			}

			codes = append(codes, code)
		}
	}

	return slices.Clip(codes)
}
