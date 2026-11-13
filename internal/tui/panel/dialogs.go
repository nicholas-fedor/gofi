// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// DialogSpec is how the TUI opens a dialog package's dialogs and takes in their outcomes. Each
// dialog package owns the specs of its dialogs, and the TUI lists them.
type DialogSpec struct {
	// Open opens the dialog a view's ask names, over the runtime. It reports false for a message
	// that is no ask of it, and may answer an ask with no dialog, such as one for a library gofi
	// does not keep here.
	Open func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool)
	// Land takes in an outcome of the dialogs, whether the dialog still shows or not, such as a
	// station added, or is nil for dialogs whose outcomes the dialog alone takes. It reports false
	// for a message that is no outcome of them.
	Land func(rt *view.Runtime, msg tea.Msg) (tea.Cmd, bool)
}
