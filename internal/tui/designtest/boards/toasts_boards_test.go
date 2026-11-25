// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
)

// boardToasts returns the stack the notifications board shows: the audio device error, the Plex
// warning and the scrobble info, oldest first.
//
// Returns:
//   - toast.Stack: the stack.
func boardToasts() toast.Stack {
	var stack toast.Stack

	stack.Push(ask.Error, "Audio device unavailable", "ALSA: device busy · run gofi doctor")
	stack.Push(ask.Warning, "Plex not linked", "Open Sources to sign in")
	stack.Push(ask.Info, "3 scrobbles queued", "Sent when Last.fm is reachable")

	return stack
}
