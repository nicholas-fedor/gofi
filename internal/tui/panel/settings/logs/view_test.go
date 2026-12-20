// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	designsettings "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// boardArea is the Log board's section area.
var boardArea = layout.Rect{Col: 45, Row: 2, Width: 73, Height: 26}

// drawnBoard draws the Log board's section, with the focus on it or not.
//
// Parameters:
//   - t: the test.
//   - focused: whether the section has the focus.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - *State: the section.
func drawnBoard(t *testing.T, focused bool) (*canvas.Canvas, *State) {
	t.Helper()

	pal := designtest.Palette(t)
	s := New(designsettings.BoardLog{})
	s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29})
	s.Read()

	cv := canvas.New(120, 36, pal.Base)
	s.Draw(cv, &boardArea, focused, pal)

	return cv, s
}

// TestDraw covers the section as the Log board draws it: the title and the pills, the entries with
// the cursor's in the selection colors, the rule and the details, cell for cell with the board.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv, _ := drawnBoard(t, true)
	rows := strings.Split(cv.Plain(), "\n")
	got := make([]string, 0, boardArea.Height)

	for _, row := range rows[boardArea.Row : boardArea.Row+boardArea.Height] {
		got = append(got, string([]rune(row)[boardArea.Col:boardArea.Col+boardArea.Width]))
	}

	assert.Equal(t, designtest.Region(t, "settings-log-120x36.txt", &boardArea), got)
	assert.Equal(t, pal.Cursor, cv.StyleAt(boardArea.Col, boardArea.Row+listTop), "the cursor's entry")
	assert.Equal(t, pal.Style(theme.Warning, theme.Background, false), cv.StyleAt(boardArea.Col+markCol,
		boardArea.Row+listTop+1), "a warning's mark")

	blurred, _ := drawnBoard(t, false)
	assert.Equal(t, pal.Dim, blurred.StyleAt(boardArea.Col, boardArea.Row+listTop), "no cursor without the focus")
}

// TestDrawEmpty covers an empty list, which shows a hint in place of the
// entries and no details.
func TestDrawEmpty(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s := New(nil)
	cv := canvas.New(120, 36, pal.Base)
	s.Draw(cv, &boardArea, true, pal)

	_, row, found := designtest.Locate(strings.Split(cv.Plain(), "\n"), emptyCopy)
	require.True(t, found)
	assert.Equal(t, boardArea.Row+listTop, row)
}

// TestLevelName covers the level each entry's details name.
func TestLevelName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "error", levelName(zerolog.FatalLevel))
	assert.Equal(t, "warning", levelName(zerolog.WarnLevel))
	assert.Equal(t, "info", levelName(zerolog.InfoLevel))
}
