// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// checkedMsg delivers whether the path of the Add folder dialog names a folder.
type checkedMsg struct {
	// err is why no folder was found at the path, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// root is the folder, expanded as the music folders setting stores it.
	root string
	// gen is the check's number.
	gen uint64
}

// A check identifies the dialog that asked.
var _ dialog.Outcome = checkedMsg{}

// add checks that a folder exists at the path, unless the path is empty.
//
// Returns:
//   - tea.Cmd: the check, which delivers a checkedMsg, or nil.
func (d *folderDialog) add() tea.Cmd {
	if d.Input.Empty() {
		d.Status = form.Status{Text: status.MissingCopy + whatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.gen++

	path, gen, check := d.Input.Text(), d.gen, d.deps.Check

	return d.deps.Run(func(context.Context) tea.Msg {
		root, err := check(path)

		return checkedMsg{err: err, owner: d, root: root, gen: gen}
	})
}

// Call returns the dialog that asked for the check, and the check's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the check's number.
func (m checkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
