// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
)

// overlayBoards returns how the rig builds the boards that show over the Albums board, with Moon
// Safari, the third album, highlighted:
//   - the help overlay board, which ? opens.
//   - the notifications board, with the audio device error, the Plex warning and the scrobble info
//     the TUI was asked to show, oldest first.
//   - the same board with the scrobble info sliding in.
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
	case "notifications-sliding-120x36":
		return slidingBoard, true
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

	for _, shown := range boardToasts() {
		r.Send(shown)
	}

	return r
}

// slidingBoard builds the notifications board with motion on and its newest toast sliding in,
// 50 ms into its slide of 200 ms. The toasts before it have slid in.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func slidingBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := localAlbumsBoard()(t, board, width, height)
	r.HoldTimers()
	r.Send(motion.SettingMsg{On: true})

	toasts := boardToasts()
	for _, shown := range toasts[:len(toasts)-1] {
		r.Send(shown)
	}

	time.Sleep(time.Second)
	r.Send(toasts[len(toasts)-1])
	time.Sleep(50 * time.Millisecond)

	return r
}

// boardToasts returns the toasts of the notifications boards, oldest first.
//
// Returns:
//   - []ask.ToastMsg: the asks that push them.
func boardToasts() []ask.ToastMsg {
	return []ask.ToastMsg{
		{Err: nil, Title: "Audio device unavailable", Body: "ALSA: device busy · run gofi doctor", Kind: ask.Error},
		{Err: nil, Title: "Plex not linked", Body: "Open Sources to sign in", Kind: ask.Warning},
		{Err: nil, Title: "3 scrobbles queued", Body: "Sent when Last.fm is reachable", Kind: ask.Info},
	}
}
