// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// themeImportDialog is the Import theme dialog, which shows over the Settings view: the file to
// import, and once it is read, its format, name and variant, its colors, and whether it reads
// well, with the colors the contrast policy changed. Import & apply keeps the adjusted theme
// and Keep original the file's colors, and either one then paints the screen with it.
//
// A themeImportDialog holds no lock, so only the update loop may use it. Its calls run outside
// the loop and hand their outcome back as messages for land.
type themeImportDialog struct {
	// keeper reads the file and keeps the theme.
	keeper ThemeKeeper
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// imported is the file read, or nil before it is.
	imported *theme.Imported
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

// themeTickMsg delivers the end of the pause after the file's path changed.
type themeTickMsg struct {
	// owner is the dialog that waits.
	owner *themeImportDialog
	// gen is the change's number.
	gen uint64
}

// themeReadMsg delivers a theme file read for import.
type themeReadMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *themeImportDialog
	// imported is the file read, or nil.
	imported *theme.Imported
	// gen is the call's number.
	gen uint64
}

// themeKeptMsg delivers the outcome of keeping an imported theme.
type themeKeptMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *themeImportDialog
	// kept is the theme kept.
	kept *theme.Theme
	// gen is the call's number.
	gen uint64
}

// Controls of the Import theme dialog, in focus order.
const (
	// themeFileControl is the File field.
	themeFileControl = 0
	// themeOriginalControl is Keep original.
	themeOriginalControl = 1
	// themeCancelControl is Cancel.
	themeCancelControl = 2
	// themeImportControl is Import & apply.
	themeImportControl = 3
	// themeControls is how many controls take focus.
	themeControls = 4
)

// The dialog's copy, from its board.
const (
	// themeImportTitle is the dialog's title.
	themeImportTitle = "Import theme"
	// themeFileCopy labels the file's field.
	themeFileCopy = "File"
	// keepOriginalCopy is the button that keeps the file's colors.
	keepOriginalCopy = "Keep original"
	// importApplyCopy is the button that keeps the adjusted theme and paints with it.
	importApplyCopy = "Import & apply"
	// readableCopy starts the status line of a theme that meets the contrast policy.
	readableCopy = "Readable"
	// adjustedCopy follows the count of the colors the policy changed.
	adjustedCopy = " adjusted for contrast"
	// hardToReadCopy starts the status line of a theme the policy could not make readable.
	hardToReadCopy = "Hard to read"
	// belowPolicyCopy follows the count of the pairs still below the policy.
	belowPolicyCopy = " below the contrast policy"
	// readDebounce is the pause after the path changes before the file is read.
	readDebounce = 250 * time.Millisecond
)

// The dialog names its blank rows, and its calls name the dialog that asked.
var (
	_ dialog.GapLister = (*themeImportDialog)(nil)
	_ dialog.Outcome   = themeTickMsg{}
	_ dialog.Outcome   = themeReadMsg{}
	_ dialog.Outcome   = themeKeptMsg{}
)

// Call returns the dialog that asked for the pause after the theme file changed, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m themeTickMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a read of a theme file, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m themeReadMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a keep of an imported theme, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m themeKeptMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// newThemeImportDialog returns the dialog with its field empty and in focus.
//
// Parameters:
//   - keeper: reads the file and keeps the theme.
//   - run: turns work into a command that runs outside the update loop.
//   - taken: the themes there are.
//
// Returns:
//   - *themeImportDialog: the dialog.
func newThemeImportDialog(keeper ThemeKeeper, run runFunc, taken []*theme.Theme) *themeImportDialog {
	return &themeImportDialog{
		keeper: keeper, run: run, imported: nil, taken: taken, status: form.Status{Text: "", Tone: form.ToneNone},
		file: form.NewInput(""), focus: form.Focus{At: themeFileControl, Count: themeControls}, gen: 0, busy: false,
	}
}

// Key handles a key press: esc and Cancel close the dialog, enter in the field reads the file
// at once, enter on Keep original or Import & apply keeps the theme, the focus keys move, and
// every other key edits the path, which is read after a pause.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *themeImportDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == themeFileControl && !d.file.CursorKey(key) && d.file.Edit(key, text):
		return d.edited(), false
	default:
		return nil, false
	}
}

// Land takes in the outcome of the dialog's calls: the pause after an edit, which reads the
// file, the file read, and the theme kept, which closes the dialog. An outcome the dialog no
// longer waits for is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read, or nil.
//   - bool: whether the dialog closed, because the theme was kept.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *themeImportDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case themeTickMsg:
		return d.read(), false, true
	case themeReadMsg:
		d.imported, d.status = msg.imported, form.Status{Text: "", Tone: form.ToneNone}
		if msg.err != nil {
			d.status = status.Failed(msg.err)
		}

		return nil, false, true
	case themeKeptMsg:
		d.busy = false

		if msg.err != nil {
			d.status, d.imported = status.Failed(msg.err), nil

			return nil, false, true
		}

		return nil, true, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// Paste puts pasted text into the field when it has focus, which is read after a pause.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the pause before the read, or nil.
func (d *themeImportDialog) Paste(text string) tea.Cmd {
	if d.focus.At != themeFileControl {
		return nil
	}

	d.file.Insert(text)

	return d.edited()
}

// Release drops nothing, since the dialog holds no credentials.
func (d *themeImportDialog) Release() {}

// edited takes in a change of the path: the file read before is dropped, and the new one is read
// after a pause.
//
// Returns:
//   - tea.Cmd: the pause, which delivers a themeTickMsg.
func (d *themeImportDialog) edited() tea.Cmd {
	d.gen++

	d.imported, d.status = nil, form.Status{Text: "", Tone: form.ToneNone}

	owner, gen := d, d.gen

	return tea.Tick(readDebounce, func(time.Time) tea.Msg { return themeTickMsg{owner: owner, gen: gen} })
}

// keep keeps a theme of the file read, unless none is read or one is being kept.
//
// Parameters:
//   - th: the adjusted theme or the original.
//
// Returns:
//   - tea.Cmd: the call, which delivers a themeKeptMsg, or nil.
func (d *themeImportDialog) keep(th *theme.Theme) tea.Cmd {
	if d.busy {
		return nil
	}

	d.busy, d.gen = true, d.gen+1

	keeper, gen := d.keeper, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		return themeKeptMsg{err: keeper.KeepTheme(ctx, th), owner: d, kept: th, gen: gen}
	})
}

// press presses the control in focus.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *themeImportDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case themeFileControl:
		return d.read(), false
	case themeCancelControl:
		return nil, true
	case themeOriginalControl, themeImportControl:
		if d.imported == nil {
			if d.status.Tone == form.ToneNone {
				d.status = form.Status{Text: status.MissingCopy + "file", Tone: form.ToneFailed}
			}

			return nil, false
		}

		if d.focus.At == themeOriginalControl {
			return d.keep(d.imported.Original), false
		}

		return d.keep(d.imported.Adjusted), false
	default:
		return nil, false
	}
}

// read reads the file the path names, unless the path is empty.
//
// Returns:
//   - tea.Cmd: the read, which delivers a themeReadMsg, or nil.
func (d *themeImportDialog) read() tea.Cmd {
	if d.file.Empty() {
		return nil
	}

	d.gen++

	keeper, gen, path, taken := d.keeper, d.gen, d.file.Text(), d.taken

	return d.run(func(ctx context.Context) tea.Msg {
		imported, err := keeper.ReadTheme(ctx, path, taken)

		return themeReadMsg{err: err, owner: d, imported: imported, gen: gen}
	})
}

// readStatus returns the status line of the file read: readable, with how many colors the
// contrast policy changed, or hard to read, with how many pairs stay below it.
//
// Parameters:
//   - imported: the file read.
//
// Returns:
//   - form.Status: the status line.
func readStatus(imported *theme.Imported) form.Status {
	if n := len(imported.Unmet); n > 0 {
		text := hardToReadCopy + style.Separator + format.Count(n, "pair", "pairs") + belowPolicyCopy

		return form.Status{Text: text, Tone: form.ToneFailed}
	}

	if n := len(imported.Adjustments); n > 0 {
		//nolint:misspell // The board spells it so.
		text := readableCopy + style.Separator + format.Count(n, "colour", "colours") + adjustedCopy

		return form.Status{Text: text, Tone: form.ToneDone}
	}

	return form.Status{Text: readableCopy, Tone: form.ToneDone}
}
