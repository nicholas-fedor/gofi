// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// add checks that the path names a folder, unless it is empty.
//
// Returns:
//   - tea.Cmd: the check, which delivers a checkedMsg, or nil.
func (d *Dialog) add() tea.Cmd {
	if d.folder.Empty() {
		d.status = form.Status{Text: status.MissingCopy + whatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.gen++

	path, gen, check := d.folder.Text(), d.gen, d.deps.Check

	return d.deps.Run(func(context.Context) tea.Msg {
		root, err := check(path)

		return checkedMsg{err: err, owner: d, root: root, gen: gen}
	})
}
