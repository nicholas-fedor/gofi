// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Spec returns the spec of the dialog that asks before something is done, as a view's
// [view.ConfirmMsg] words it. Its outcome is the ask's own.
//
// Returns:
//   - view.DialogSpec: the spec.
func Spec() view.DialogSpec {
	return view.DialogSpec{
		Open: func(_ *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			asked, ok := msg.(view.ConfirmMsg)
			if !ok {
				return nil, nil, false
			}

			lines := make([]Line, 0, len(asked.Lines))
			for _, line := range asked.Lines {
				lines = append(lines, Line{Text: line.Text, Tone: line.Tone})
			}

			return New(asked.Title, asked.Button, lines, asked.Yes), nil, true
		},
		Land: nil,
	}
}
