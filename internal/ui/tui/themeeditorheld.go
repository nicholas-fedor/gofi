// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// Copy of the warning toast of a flow dialog refused while the theme editor holds edits out of
// sight. No board shows it.
const (
	// editorHeldTitle says the theme editor's edits come first.
	editorHeldTitle = "Finish the theme first"
	// editorHeldBody says how the editor shows again.
	editorHeldBody = "Make the window larger"
)

// editorHeld reports whether the theme editor is open in a window smaller than the full layout,
// where it neither shows nor takes keys, with edits it has not saved.
//
// Returns:
//   - bool: whether a hidden editor holds unsaved edits.
func (m *Model) editorHeld() bool {
	editor, ok := m.view.dialog.(*themeEditor)

	return ok && !m.view.dialogShows(m.width, m.height) && editor.changed()
}

// refuseFlow refuses a flow dialog while a hidden theme editor holds unsaved edits, which the
// dialog would drop as it took the editor's place, and notes the refusal for its toast. The
// editor keeps its edits and shows again once the window grows back.
//
// Returns:
//   - bool: whether the flow is refused.
func (m *Model) refuseFlow() bool {
	if !m.editorHeld() {
		return false
	}

	m.view.refused = true

	return true
}

// refusedToast raises the warning toast of a flow dialog refused since the last update.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil when nothing was refused.
func (m *Model) refusedToast() tea.Cmd {
	if !m.view.refused {
		return nil
	}

	m.view.refused = false

	return m.view.toasts.Push(toast.Warning, editorHeldTitle, editorHeldBody)
}
