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
