// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Dialog is a confirm dialog, such as the one that asks before a music folder is removed. It
// looks as the Sources view's remove dialog does: its lines of text, then Cancel and its action
// at its bottom right.
//
// A Dialog holds no lock, so only the update loop may use it.
type Dialog struct {
	// confirm takes the dialog's action.
	confirm func() tea.Cmd
	// title is the title in the top border, such as Remove ~/Music.
	title string
	// action names the primary button, such as Remove.
	action string
	// lines are the rows of text.
	lines []Line
	// focus is the button in focus: Cancel, then the action.
	focus form.Focus
}

// Line is one row of text of a confirm dialog.
type Line struct {
	// Text is the row.
	Text string
	// Tone colors it, on the surface.
	Tone theme.Token
}

// Panel is a confirm dialog that shows over the main panel, such as the one that asks before one
// of gofi's own playlists is deleted.
type Panel struct {
	// Dialog is the dialog.
	*Dialog
}

// Buttons of a confirm dialog in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order.
const (
	// CancelControl is the Cancel button.
	CancelControl = iota
	// ActionControl is the action's button.
	ActionControl
	// controls is how many controls take focus.
	controls
)

// The confirm dialogs are open dialogs, and a Panel shows over the main panel.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ dialog.Dialog    = Panel{Dialog: nil}
	_ dialog.OverPanel = Panel{Dialog: nil}
)

// New returns a confirm dialog with the focus on its action.
//
// Parameters:
//   - title: the title.
//   - action: the action's button.
//   - lines: the rows of text.
//   - confirm: takes the action.
//
// Returns:
//   - *Dialog: the dialog.
func New(title, action string, lines []Line, confirm func() tea.Cmd) *Dialog {
	return &Dialog{
		confirm: confirm, title: title, action: action, lines: slices.Clone(lines),
		focus: form.Focus{At: ActionControl, Count: controls},
	}
}

// Focus returns the button in focus.
//
// Returns:
//   - int: the button's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
}

// Land takes in no outcome, since the dialog makes no call of its own.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false.
//   - bool: false.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Lines returns the rows of text.
//
// Returns:
//   - []Line: a copy of the rows.
func (d *Dialog) Lines() []Line {
	return slices.Clone(d.lines)
}

// Release drops nothing, since the dialog holds nothing that must not outlive it.
func (d *Dialog) Release() {}

// Title returns the title in the top border.
//
// Returns:
//   - string: the title.
func (d *Dialog) Title() string {
	return d.title
}

// OverPanel marks the dialog as one that shows over the main panel.
func (Panel) OverPanel() {}
