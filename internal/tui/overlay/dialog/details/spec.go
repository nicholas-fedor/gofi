// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Spec returns the spec of the dialog of a track's details, which an [ask.DetailsMsg] opens.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec() dialog.Spec {
	return dialog.Spec{
		Open: func(_ *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(ask.DetailsMsg)
			if !ok {
				return nil, nil, false
			}

			return newDialog(&asked), nil, true
		},
		Land:  nil,
		Stray: nil,
	}
}
