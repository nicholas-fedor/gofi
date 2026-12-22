// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/logging"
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

// TestDraw covers the section cell for cell as the Log board draws it, with the title and the
// pills, the entries with the cursor's in the selection colors, the rule, and the details.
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

// TestDrawEmpty covers an empty list, which shows a hint in place of the entries and no details.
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

// TestDrawLongEntry covers an entry too long for its row. The row cuts it short and leaves the
// frame nothing to unfold, and the details show its whole message and failure.
func TestDrawLongEntry(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	message := strings.TrimSpace(strings.Repeat("scan the music folder ", 5)) + " message-end"
	failure := strings.TrimSpace(strings.Repeat("read the file ", 8)) + " failure-end"

	for _, entry := range []logging.Entry{
		{Time: time.Time{}, Message: message, Error: failure, Fields: nil, Level: zerolog.ErrorLevel},
		{Time: time.Time{}, Message: "scan", Error: failure, Fields: nil, Level: zerolog.ErrorLevel},
	} {
		s := New(&growing{entries: []logging.Entry{entry}})
		s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29})
		s.Read()

		cv := canvas.New(120, 36, pal.Base)
		s.Draw(cv, &boardArea, true, pal)

		rows := strings.Split(cv.Plain(), "\n")
		details := strings.Join(rows[boardArea.Row+listTop+1:], "\n")

		assert.Contains(t, rows[boardArea.Row+listTop], "…", "the row cuts the entry short")
		assert.Empty(t, cv.Cuts(), "nothing unfolds")
		assert.Contains(t, details, entry.Message[strings.LastIndex(entry.Message, " ")+1:], "the whole message")
		assert.Contains(t, details, "failure-end", "the whole failure")
	}
}

// TestLevelName covers the level each entry's details name.
func TestLevelName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "error", levelName(zerolog.FatalLevel))
	assert.Equal(t, "warning", levelName(zerolog.WarnLevel))
	assert.Equal(t, "info", levelName(zerolog.InfoLevel))
}
