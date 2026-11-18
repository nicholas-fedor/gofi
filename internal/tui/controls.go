// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// Controls is the part of the playback controller the TUI drives: the player's transport keys,
// and the plays and queue edits of the views.
type Controls interface {
	panelview.Player
	transport.Controls
}
