// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Spec returns the spec of the dialog that asks before something is done, as a view's
// [ask.ConfirmMsg] words it. Its outcome is that of the ask.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec() dialog.Spec {
	return dialog.Spec{
		Open: func(_ *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(ask.ConfirmMsg)
			if !ok {
				return nil, nil, false
			}

			lines := make([]Line, 0, len(asked.Lines))
			for _, line := range asked.Lines {
				lines = append(lines, Line{Text: line.Text, Tone: line.Tone})
			}

			return New(asked.Title, asked.Button, lines, asked.Yes), nil, true
		},
		Land:  nil,
		Stray: nil,
	}
}
