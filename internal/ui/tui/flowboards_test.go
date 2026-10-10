// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// flowBoard is a flow board whose dialog shows over a placeholder of another board: the board
// the TUI draws under the dialog, and the dialog's box.
type flowBoard struct {
	// backdrop is the file of the board the dialog shows over.
	backdrop string
	// box is the dialog's box on the flow board, borders included.
	box rect
}

// flowBoards returns the flow boards, by file name. Their boards draw the screen under the
// dialog as a placeholder, which the TUI does not draw: the Sources panel without its add
// source button, two cards without their kinds, statuses or details where the Sources board
// shows four, and the sidebar without the open Sources view marked. The design frames keep the
// boards as they are, and the tests take the cells under the dialog from the Sources board.
func flowBoards() map[string]flowBoard {
	return map[string]flowBoard{
		"flow-add-navidrome-120x36.txt": {
			backdrop: "sources-120x36.txt",
			box:      rect{col: 28, row: 6, width: subsonicWidth, height: formHeight(subsonicFields)},
		},
		"flow-link-plex-120x36.txt": {
			backdrop: "sources-120x36.txt", box: rect{col: 32, row: 8, width: plexWidth, height: plexHeight},
		},
		"flow-jellyfin-quick-connect-120x36.txt": {
			backdrop: "sources-120x36.txt",
			box:      rect{col: 30, row: 6, width: jellyfinWidth, height: formHeight(jellyfinFields)},
		},
	}
}

// flowBoardDialog returns the flow dialog a flow board shows over the Sources board, or nil for
// the Sources board itself.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - flowDialog: the dialog, or nil.
func flowBoardDialog(t *testing.T, board string) flowDialog {
	t.Helper()

	switch board {
	case "flow-add-navidrome-120x36":
		return subsonicBoard(t)
	case "flow-link-plex-120x36":
		return plexBoard(t)
	case "flow-jellyfin-quick-connect-120x36":
		return jellyfinBoard(t)
	default:
		return nil
	}
}

// designFrame returns the frame a design board expects the TUI to draw, one line per row: the
// board's frame, or for a flow board, its dialog over its backdrop board's frame.
//
// Parameters:
//   - t: the test.
//   - file: the board's file under testdata/design.
//
// Returns:
//   - string: the frame.
func designFrame(t *testing.T, file string) string {
	t.Helper()

	want := readFrame(t, file)

	board, ok := flowBoards()[filepath.Base(file)]
	if !ok {
		return strings.Join(want, "\n")
	}

	under := readFrame(t, filepath.Join(filepath.Dir(file), board.backdrop))
	require.Len(t, under, len(want))

	for row := board.box.row; row < board.box.row+board.box.height; row++ {
		dialog, backdrop := []rune(want[row]), []rune(under[row])
		end := board.box.col + board.box.width

		under[row] = string(backdrop[:board.box.col]) + string(dialog[board.box.col:end]) + string(backdrop[end:])
	}

	return strings.Join(under, "\n")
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
