// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSearchHeldBackRows covers the SoundCloud search board's tracks that do not play in full. The
// preview and the blocked track are dim throughout: title, uploader, label and length. Their
// labels, preview only and unavailable, end at column 111, a space left of the length's column. The
// tracks around them keep their colors.
func TestSearchHeldBackRows(t *testing.T) {
	t.Parallel()

	file := filepath.Join(designtest.Dir(t), "search-120x36-soundcloud.txt")
	st := stateFor(file)
	vw := designView(t, file)
	pal := designtest.Palette(t)
	cv := render(120, 36, &st, &vw, pal)
	rows := strings.Split(cv.Plain(), "\n")

	dim := pal.Style(theme.TextDim, theme.Background, false)

	for _, held := range []struct {
		title, uploader, label string
		row                    int
	}{
		{title: "Massive Attack - Teardrop", uploader: "Massive Attack ", label: "preview only", row: 13},
		{title: "Teardrop (Mad Professor Mix)", uploader: "Mad Professor ", label: "unavailable", row: 17},
	} {
		title := columnOf(t, rows[held.row], held.title, 0)
		end := columnOf(t, rows[held.row], held.label, 0) + len(held.label) - 1
		assert.Equal(t, 111, end, "%s ends at column 111", held.label)

		for _, col := range []int{title, columnOf(t, rows[held.row], held.uploader, title+1), end, 116} {
			assert.Equal(t, dim, cv.StyleAt(col, held.row), "%s at column %d", held.label, col)
		}
	}

	assert.NotEqual(t, dim, cv.StyleAt(columnOf(t, rows[14], "Teardrop", 0), 14), "a track that plays keeps its colors")
}

// columnOf returns the column where text first shows on a row from column from on, failing the
// test when it does not show.
//
// Parameters:
//   - t: the test.
//   - row: the row, one rune a cell.
//   - text: the text.
//   - from: the first column to look from.
//
// Returns:
//   - int: the column.
func columnOf(t *testing.T, row, text string, from int) int {
	t.Helper()

	runes := []rune(row)

	for col := from; col < len(runes); col++ {
		if strings.HasPrefix(string(runes[col:]), text) {
			return col
		}
	}

	require.Failf(t, "text not on the row", "%q in %q", text, row)

	return 0
}
