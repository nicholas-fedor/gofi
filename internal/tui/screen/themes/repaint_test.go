// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themes_test

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gofisettings "github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// sgrPattern matches one SGR escape sequence and captures its parameters.
var sgrPattern = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// TestTerminalFrameUsesBasicSGR covers a whole frame drawn with the Terminal theme at 120x36 with
// the design state. It covers the frame again with the help overlay dimming it. Every escape
// sequence uses only the basic SGR codes, with no 24-bit or 256-color code. The frame so takes on
// the terminal's own palette.
func TestTerminalFrameUsesBasicSGR(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := terminalModel(t)
		frame := r.Screen().View().Content

		assertBasicSGR(t, frame)

		codes := sgrCodes(frame)
		for _, want := range []int{30, 36, 39, 46, 49, 90, 97, 100} {
			assert.Contains(t, codes, want, "the frame uses code %d", want)
		}

		r.Press(keymap.Help)

		dimmed := r.Screen().View().Content
		require.Contains(t, r.Frame(), "Keyboard shortcuts")
		assertBasicSGR(t, dimmed)
	})
}

// terminalModel builds the TUI at 120x36 painted with the Terminal theme in the light appearance,
// showing the design state.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func terminalModel(t *testing.T) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{gofisettings.ThemeKey: theme.Terminal().ID, gofisettings.AppearanceKey: "light"},
		Options:  nil, Sources: nil, HoldTimers: false,
	})

	r.Size(120, 36)
	r.Send(live.StateMsg(designtest.State()))

	return r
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
