// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
)

// Spec returns the spec of the Link ListenBrainz dialog, which opens for a view's ask to link
// ListenBrainz, or nothing while gofi has nothing to link with, and whose outcome is its own.
//
// Parameters:
//   - linker: checks the token and stores it, or nil.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(linker link.Linker) dialog.Spec {
	return dialog.Spec{
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(ask.LinkScrobbleMsg)
			switch {
			case !ok || asked.Service != scrobble.ListenBrainz:
				return nil, nil, false
			case linker == nil:
				return nil, nil, true
			default:
				return newDialog(listenBrainzDeps{Linker: linker, Run: rt.Run}), nil, true
			}
		},
		Land:  nil,
		Stray: nil,
	}
}
