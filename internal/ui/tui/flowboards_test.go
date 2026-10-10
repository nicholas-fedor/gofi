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
// the TUI draws under the dialog, the dialog's box, and the board's defects the test corrects.
type flowBoard struct {
	// backdrop is the file of the board the dialog shows over.
	backdrop string
	// fixes are the board's reported defects, corrected until the board is.
	fixes []boardFix
	// box is the dialog's box on the flow board, borders included.
	box rect
}

// boardFix is a reported board defect that the test corrects until the board is fixed: a row's
// text as the board has it, and as every other board would place it. The test fails once the
// board no longer has the defect, so the fix goes with it.
type boardFix struct {
	// board is the text as the board has it.
	board string
	// fixed is the text as the other boards place it.
	fixed string
	// row is the board's row.
	row int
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
		"flow-keyring-unavailable-120x36.txt": {
			backdrop: "sources-120x36.txt", box: rect{col: 27, row: 6, width: keyringWidth, height: keyringHeight},
			// The board ends Continue one cell short of where every other flow board ends its
			// last button.
			fixes: []boardFix{{
				row: 21, board: "Continue    │", fixed: " Continue   │",
			}},
		},
		"flow-import-theme-120x36.txt": {
			backdrop: "settings-appearance-120x36.txt", fixes: nil,
			box: rect{col: 24, row: 5, width: themeImportWidth, height: themeImportHeight},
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
	case "flow-keyring-unavailable-120x36":
		return keyringBoard()
	case "flow-import-theme-120x36":
		return themeImportBoard(t)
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

	for _, fix := range board.fixes {
		require.Contains(t, want[fix.row], fix.board, "the board's defect is gone, so its fix goes too")

		want[fix.row] = strings.Replace(want[fix.row], fix.board, fix.fixed, 1)
	}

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
