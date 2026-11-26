// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// designFrame returns the frame a design board expects the TUI to draw, one line per row. A flow
// board draws its dialog over the board it shows over, as the TUI does.
//
// Parameters:
//   - t: the test.
//   - file: the path of the board's file under internal/tui/testdata/design.
//
// Returns:
//   - string: the frame.
func designFrame(t *testing.T, file string) string {
	t.Helper()

	return strings.Join(readFrame(t, file), "\n")
}

// readFrame reads a design frame, one string per row.
//
// Parameters:
//   - t: the test.
//   - file: the frame's file.
//
// Returns:
//   - []string: the rows.
func readFrame(t *testing.T, file string) []string {
	t.Helper()

	data, err := os.ReadFile(file)
	require.NoError(t, err)

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}
