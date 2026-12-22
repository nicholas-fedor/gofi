// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// designBoard returns how the rig builds a design board, which runs the whole TUI over fakes. It
// fails the test for a board the rig does not build.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build.
func designBoard(t *testing.T, board string) boardBuild {
	t.Helper()

	if build, ok := rigBoard(board); ok {
		return build
	}

	build, ok := serviceBoards(t, board)
	if !ok {
		require.Failf(t, "the board is not built", "the rig builds %s", board)
	}

	return build
}

// designMenu returns the sources that the boards of the source menu list. The local files and
// Navidrome are connected with the counts the boards show, with Navidrome at its host. Jellyfin is
// not checked yet, and Plex waits to be signed in to.
//
// Returns:
//   - []sourcelist.Choice: the sources, in menu order.
func designMenu() []sourcelist.Choice {
	return []sourcelist.Choice{
		{Key: source.LocalKey, Name: localName, Count: menuLocalCount, Status: source.StatusConnected, Counted: true},
		{Key: "jellyfin:1", Name: "Jellyfin", Count: 0, Status: source.StatusUnchecked, Counted: false},
		{
			Key: designtest.ServerKey, Name: boardServerName, Host: boardServerHost, Count: menuServerCount,
			Status: source.StatusConnected, Counted: true,
		},
		{Key: "plex:2", Name: "Plex", Count: 0, Status: source.StatusSignIn, Counted: false},
	}
}
