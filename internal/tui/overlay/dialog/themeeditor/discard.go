// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// cancel closes the editor, or asks first with Discard changes when anything changed.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed.
func (d *Dialog) cancel() (tea.Cmd, bool) {
	if !d.Changed() {
		return nil, true
	}

	name := d.name.Text()
	if name == "" {
		name = d.startName
	}

	line := name + style.Separator + format.Count(d.changes(), colourCopy, coloursCopy) + changedCopy

	d.confirm = confirmdialog.New(discardTitle, discardCopy, []confirmdialog.Line{{Text: line, Tone: theme.TextMuted}},
		func() tea.Cmd {
			d.discarded = true

			return nil
		})

	return nil, false
}

// closeConfirm takes in Discard changes closing. Discard closes the editor too, and Cancel goes
// back to it.
//
// Returns:
//   - bool: whether the editor closed.
func (d *Dialog) closeConfirm() bool {
	d.confirm = nil

	return d.discarded
}
