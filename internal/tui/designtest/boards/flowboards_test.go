// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// flowBoardDialog returns the flow dialog a flow board shows over the Sources or the Settings
// board, or nil for those boards themselves.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - dialog.Dialog: the dialog, or nil.
func flowBoardDialog(t *testing.T, board string) dialog.Dialog {
	t.Helper()

	switch board {
	case "flow-add-navidrome-120x36":
		return subsonicBoard(t)
	case "flow-add-navidrome-120x36-api-key":
		return subsonicKeyBoard(t)
	case "flow-link-plex-120x36":
		return plexBoard(t)
	case "flow-jellyfin-quick-connect-120x36":
		return jellyfinBoard(t)
	case "flow-keyring-unavailable-120x36":
		return keyringBoard()
	case "flow-import-theme-120x36":
		return themeImportBoard(t)
	case "flow-add-youtube-120x36":
		return youtubeFormBoard(t)
	case "flow-add-youtube-120x36-google-code":
		return youtubeCodeBoard(t)
	default:
		return nil
	}
}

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
