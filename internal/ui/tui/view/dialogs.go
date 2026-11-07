// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// DialogSpec is how the TUI opens a dialog package's dialogs and takes in their outcomes. Each
// dialog package owns the specs of its dialogs, and the TUI lists them.
type DialogSpec struct {
	// Open opens the dialog a view's ask names, over the runtime. It reports false for a message
	// that is no ask of it, and may answer an ask with no dialog, such as one for a library gofi
	// does not keep here.
	Open func(rt *Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool)
	// Land takes in an outcome of the dialogs, whether the dialog still shows or not, such as a
	// station added, or is nil for dialogs whose outcomes the dialog alone takes. It reports false
	// for a message that is no outcome of them.
	Land func(rt *Runtime, msg tea.Msg) (tea.Cmd, bool)
}

// LogMsg asks the TUI to log a failure a dialog shows on its own, such as a station that could
// not be added, whose dialog says why.
type LogMsg struct {
	// Err is the failure.
	Err error
	// Msg says what failed, such as could not add the station.
	Msg string
}

// ConfirmMsg asks for a dialog that asks before something is done, such as before a scrobbling
// service is unlinked.
type ConfirmMsg struct {
	// Yes does it, once the dialog's button is pressed.
	Yes func() tea.Cmd
	// Title is the dialog's title.
	Title string
	// Button is the button that does it, such as Unlink.
	Button string
	// Lines are the dialog's rows, which say what it does.
	Lines []ConfirmLine
}

// ConfirmLine is one row of a [ConfirmMsg]'s dialog.
type ConfirmLine struct {
	// Text is the row.
	Text string
	// Tone colors it, on the dialog's surface.
	Tone theme.Token
}

// LinkScrobbleMsg asks for the dialog that links a scrobbling service.
type LinkScrobbleMsg struct {
	// Service is the service, such as [scrobble.Lastfm].
	Service string
}
