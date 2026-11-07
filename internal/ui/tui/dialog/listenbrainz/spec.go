// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Spec returns the spec of the Link ListenBrainz dialog, which opens for a view's ask to link
// ListenBrainz and opens nothing while gofi has nothing to link with. Its outcome is the dialog's
// own.
//
// Parameters:
//   - linker: checks the token and stores it, or nil.
//
// Returns:
//   - view.DialogSpec: the spec.
func Spec(linker Linker) view.DialogSpec {
	return view.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(view.LinkScrobbleMsg)
			switch {
			case !ok || asked.Service != scrobble.ListenBrainz:
				return nil, nil, false
			case linker == nil:
				return nil, nil, true
			default:
				return New(Deps{Linker: linker, Run: rt.Run}), nil, true
			}
		},
		Land: nil,
	}
}
