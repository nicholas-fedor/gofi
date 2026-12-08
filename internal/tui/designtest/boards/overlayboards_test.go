// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// overlayBoards returns how the rig builds the boards that show over the Albums board, with Moon
// Safari, the third album, highlighted:
//   - the help overlay board, which ? opens.
//   - the notifications board, with the audio device error, the Plex warning and the scrobble info
//     the TUI was asked to show, oldest first.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func overlayBoards(board string) (boardBuild, bool) {
	switch board {
	case "help-overlay-120x36":
		return localAlbumsBoard(keymap.Help), true
	case "notifications-errors-120x36":
		return notificationsBoard, true
	default:
		return nil, false
	}
}

// notificationsBoard builds the notifications board.
//
// The toasts come as the asks a view sends. Their timeouts are left waiting, and all three toasts
// show at once.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func notificationsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := localAlbumsBoard()(t, board, width, height)
	r.HoldTimers()

	for _, shown := range []ask.ToastMsg{
		{Err: nil, Title: "Audio device unavailable", Body: "ALSA: device busy · run gofi doctor", Kind: ask.Error},
		{Err: nil, Title: "Plex not linked", Body: "Open Sources to sign in", Kind: ask.Warning},
		{Err: nil, Title: "3 scrobbles queued", Body: "Sent when Last.fm is reachable", Kind: ask.Info},
	} {
		r.Send(shown)
	}

	return r
}
