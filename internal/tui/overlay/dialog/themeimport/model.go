// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Keeper keeps the themes the dialog imports. Its calls run outside the update loop.
type Keeper interface {
	// KeepTheme keeps an imported theme, so the theme picker lists it from now on.
	KeepTheme(ctx context.Context, th *theme.Theme) error
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Keeper keeps the theme.
	Keeper Keeper
	// Read reads a theme file for import, with an ID and a name no theme of taken has, as
	// [importer.ReadTheme] does. Its calls run outside the update loop.
	Read func(ctx context.Context, path string, taken []*theme.Theme) (*importer.Imported, error)
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Import theme dialog, which shows over the Settings view. It asks for the file to
// import. Once the file is read, the dialog shows its format, name and variant and its colors.
// It also says whether the theme reads well, with the colors the contrast policy changed. Import
// & apply keeps the adjusted theme, and Keep original the file's colors. Either one then paints
// the screen with it.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the loop and
// hand their outcome back as messages for Land.
type Dialog struct {
	// deps reads the file and keeps the theme.
	deps Deps
	// imported is the file read, or nil before it is.
	imported *importer.Imported
	// taken are the themes there are, whose IDs and names the import must not take.
	taken []*theme.Theme
	// status is the status line, when no file has been read.
	status form.Status
	// file is the file's path.
	file form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// busy reports whether the theme is being kept.
	busy bool
}

// Controls of the Import theme dialog in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order.
const (
	// FileControl is the File field.
	FileControl = 0
	// OriginalControl is Keep original.
	OriginalControl = 1
	// CancelControl is Cancel.
	CancelControl = 2
	// ImportControl is Import & apply.
	ImportControl = 3
	// Controls is how many controls take focus.
	Controls = 4
)

// The dialog's copy, from its board.
const (
	// title is the dialog's title.
	title = "Import theme"
	// keepOriginalCopy is the button that keeps the file's colors.
	keepOriginalCopy = "Keep original"
	// importApplyCopy is the button that keeps the adjusted theme and paints with it.
	importApplyCopy = "Import & apply"
	// adjustedCopy follows the count of the colors the contrast policy changed.
	adjustedCopy = " adjusted for contrast"
	// readDebounce is the pause after the path changes before the file is read.
	readDebounce = 250 * time.Millisecond
)

// The dialog is an open dialog that names its blank rows.
var (
	_ dialog.Dialog = (*Dialog)(nil)
	_ box.GapLister = (*Dialog)(nil)
)

// New returns the dialog with its field empty and in focus.
//
// Parameters:
//   - deps: the keeper that reads the file and keeps the theme, and how its calls run.
//   - taken: the themes there are.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps, taken []*theme.Theme) *Dialog {
	return &Dialog{
		deps: deps, imported: nil, taken: taken, status: form.Status{Text: "", Tone: form.ToneNone},
		file: form.NewInput(""), focus: form.Focus{At: FileControl, Count: Controls}, gen: 0, busy: false,
	}
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
}

// Land takes in the outcome of the dialog's calls:
//   - the pause after an edit, which reads the file.
//   - the file read.
//   - the theme kept, which closes the dialog.
//
// An outcome the dialog no longer waits for is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read the pause starts, or nil.
//   - bool: whether the dialog closed, because the theme was kept.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case tickMsg:
		return d.read(), false, true
	case readMsg:
		d.imported, d.status = msg.imported, form.Status{Text: "", Tone: form.ToneNone}
		if msg.err != nil {
			d.status = status.Failed(msg.err)
		}

		return nil, false, true
	case ask.ThemeKeptMsg:
		d.busy = false

		if msg.Err != nil {
			d.status, d.imported = status.Failed(msg.Err), nil

			return nil, false, true
		}

		return nil, true, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// Release drops nothing, since the dialog holds no credentials.
func (d *Dialog) Release() {}

// Status returns the status line, which shows while no file has been read.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}
