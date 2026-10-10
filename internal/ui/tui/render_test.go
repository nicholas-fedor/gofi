// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRenderMatchesDesign covers render reproducing each plain-text design board under
// testdata/design at the board's own size.
func TestRenderMatchesDesign(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "design", "*.txt"))
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(file)
			require.NoError(t, err)

			want := strings.TrimSuffix(string(data), "\n")
			lines := strings.Split(want, "\n")
			width, height := len([]rune(lines[0])), len(lines)

			st := stateFor(file)
			vw := designView(t, file)
			got := render(width, height, &st, &vw, gofiPalette(t)).Plain()

			assert.Equal(t, want, got)
		})
	}
}

// boardFix corrects one defect of a design board: text on one row of its frame that the TUI
// draws otherwise.
type boardFix struct {
	// board is the text the board shows.
	board string
	// fixed is the text the TUI draws in its place.
	fixed string
	// row is the frame row.
	row int
}

// TestRenderMatchesCorrectedDesign covers render reproducing the boards under testdata/design/next
// whose views the TUI implements but whose boards have a defect, once each defect is corrected.
// The frames stay as the boards draw them until the boards are fixed in Penpot.
//
// The Sources board leaves the SOURCES header of the sidebar unselected, so no row shows the
// open view, while every other board selects the open view's row.
func TestRenderMatchesCorrectedDesign(t *testing.T) {
	t.Parallel()

	// tests lists each board with the corrections of its defects.
	tests := map[string][]boardFix{
		"sources-120x36.txt": {{row: 8, board: "│  SOURCES  ", fixed: "│▎ SOURCES  "}},
	}

	for name, fixes := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			file := filepath.Join("testdata", "design", "next", name)

			data, err := os.ReadFile(file)
			require.NoError(t, err)

			lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			for _, fix := range fixes {
				require.True(t, strings.HasPrefix(lines[fix.row], fix.board), "row %d shows the defect", fix.row)

				lines[fix.row] = fix.fixed + strings.TrimPrefix(lines[fix.row], fix.board)
			}

			width, height := len([]rune(lines[0])), len(lines)
			st := stateFor(file)
			vw := designView(t, file)

			assert.Equal(t, strings.Join(lines, "\n"), render(width, height, &st, &vw, gofiPalette(t)).Plain())
		})
	}
}
