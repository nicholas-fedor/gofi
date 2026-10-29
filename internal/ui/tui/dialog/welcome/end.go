// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"
)

// dismiss records that the first run was dismissed, so it shows at no later start until the
// setting is reset.
//
// Returns:
//   - tea.Cmd: the caller's record of the dismissal, or nil when it dismisses for the session
//     only.
func (d *Dialog) dismiss() tea.Cmd {
	if d.deps.Dismiss == nil {
		return nil
	}

	return d.deps.Dismiss()
}

// skip closes the dialog and keeps nothing it picked. The screen goes back to the theme it
// showed, and the count in flight stops. The first run shows no more.
//
// Returns:
//   - tea.Cmd: the command that records the first run dismissed, or nil.
func (d *Dialog) skip() tea.Cmd {
	d.stopCount()
	d.deps.Apply(d.kept.Name, d.kept.Mode)

	return d.dismiss()
}

// start keeps what the dialog picked: the folders, which are then scanned, and the theme. The
// count in flight stops, and the first run shows no more.
//
// Returns:
//   - tea.Cmd: the commands that record the first run dismissed and keep the theme, and the one
//     that keeps the folders and scans them.
func (d *Dialog) start() tea.Cmd {
	d.stopCount()

	folders := d.folderTexts()
	cmds := []tea.Cmd{d.dismiss()}

	if len(folders) > 0 {
		cmds = append(cmds, d.deps.Keep(folders))
	}

	if d.deps.KeepTheme != nil {
		cmds = append(cmds, d.deps.KeepTheme(d.pick))
	}

	return tea.Batch(cmds...)
}
