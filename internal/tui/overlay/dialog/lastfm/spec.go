// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Spec returns the spec of the Link Last.fm dialog, which opens for a view's ask to link Last.fm
// and opens nothing while gofi has nothing to link with. Its outcome is the dialog's own.
//
// Parameters:
//   - linker: starts the sign-in and waits for it, or nil.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(linker Linker) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(ask.LinkScrobbleMsg)
			switch {
			case !ok || asked.Service != scrobble.Lastfm:
				return nil, nil, false
			case linker == nil:
				return nil, nil, true
			default:
				return New(Deps{Parent: rt.Ctx, Linker: linker, Run: rt.Run}), nil, true
			}
		},
		Land: nil,
	}
}
