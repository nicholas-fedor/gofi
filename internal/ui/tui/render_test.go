// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestRenderMatchesDesign covers render reproducing each plain-text design board under
// testdata/design at the board's own size. A flow board's dialog is drawn over the board it shows
// over.
func TestRenderMatchesDesign(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "design", "*.txt"))
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			t.Parallel()

			want := designFrame(t, file)
			lines := strings.Split(want, "\n")
			width, height := len([]rune(lines[0])), len(lines)

			st := stateFor(file)
			vw := designView(t, file)
			got := render(width, height, &st, &vw, designtest.Palette(t)).Plain()

			assert.Equal(t, want, got)
		})
	}
}

// render draws one frame of the given size on a new canvas, with the help overlay over it while it
// shows. Only the full layout draws album covers.
//
// Parameters:
//   - width: the window width in cells.
//   - height: the window height in cells.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
//
// Returns:
//   - *canvas.Canvas: the frame.
func render(width, height int, st *playback.State, vw *view, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(width, height, pal.Base)

	renderOn(cv, st, vw, pal)

	return cv
}
