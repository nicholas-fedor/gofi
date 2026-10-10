// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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
	status flowStatus
	// file is the file's path.
	file textField
	// focus is the control in focus.
	focus focusRing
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
		keeper: keeper, run: run, imported: nil, taken: taken, status: flowStatus{text: "", tone: toneNone},
		file: newTextField(""), focus: focusRing{at: themeFileControl, count: themeControls}, gen: 0, busy: false,
	}
}

// edited takes in a change of the path: the file read before is dropped, and the new one is read
// after a pause.
//
// Returns:
//   - tea.Cmd: the pause, which delivers a themeTickMsg.
func (d *themeImportDialog) edited() tea.Cmd {
	d.gen++

	d.imported, d.status = nil, flowStatus{text: "", tone: toneNone}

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

// key handles a key press: esc and Cancel close the dialog, enter in the field reads the file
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
func (d *themeImportDialog) key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == escKey:
		return nil, true
	case key == enterKey:
		return d.press()
	case d.focus.move(key):
		return nil, false
	case d.focus.at == themeFileControl && !d.file.cursorKey(key) && d.file.edit(key, text):
		return d.edited(), false
	default:
		return nil, false
	}
}

// land takes in the outcome of the dialog's calls: the pause after an edit, which reads the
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
func (d *themeImportDialog) land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case themeTickMsg:
		return d.read(), false, true
	case themeReadMsg:
		d.imported, d.status = msg.imported, flowStatus{text: "", tone: toneNone}
		if msg.err != nil {
			d.status = failedStatus(msg.err)
		}

		return nil, false, true
	case themeKeptMsg:
		d.busy = false

		if msg.err != nil {
			d.status, d.imported = failedStatus(msg.err), nil

			return nil, false, true
		}

		return nil, true, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// paste puts pasted text into the field when it has focus, which is read after a pause.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the pause before the read, or nil.
func (d *themeImportDialog) paste(text string) tea.Cmd {
	if d.focus.at != themeFileControl {
		return nil
	}

	d.file.insert(text)

	return d.edited()
}

// press presses the control in focus.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *themeImportDialog) press() (tea.Cmd, bool) {
	switch d.focus.at {
	case themeFileControl:
		return d.read(), false
	case themeCancelControl:
		return nil, true
	case themeOriginalControl, themeImportControl:
		if d.imported == nil {
			if d.status.tone == toneNone {
				d.status = flowStatus{text: missingCopy + "file", tone: toneFailed}
			}

			return nil, false
		}

		if d.focus.at == themeOriginalControl {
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
	if d.file.empty() {
		return nil
	}

	d.gen++

	keeper, gen, path, taken := d.keeper, d.gen, d.file.text(), d.taken

	return d.run(func(ctx context.Context) tea.Msg {
		imported, err := keeper.ReadTheme(ctx, path, taken)

		return themeReadMsg{err: err, owner: d, imported: imported, gen: gen}
	})
}

// release drops nothing, since the dialog holds no credentials.
func (d *themeImportDialog) release() {}

// readStatus returns the status line of the file read: readable, with how many colors the
// contrast policy changed, or hard to read, with how many pairs stay below it.
//
// Parameters:
//   - imported: the file read.
//
// Returns:
//   - flowStatus: the status line.
func readStatus(imported *theme.Imported) flowStatus {
	if n := len(imported.Unmet); n > 0 {
		text := hardToReadCopy + separator + counted(n, "pair", "pairs") + belowPolicyCopy

		return flowStatus{text: text, tone: toneFailed}
	}

	if n := len(imported.Adjustments); n > 0 {
		//nolint:misspell // The board spells it so.
		text := readableCopy + separator + counted(n, "colour", "colours") + adjustedCopy

		return flowStatus{text: text, tone: toneDone}
	}

	return flowStatus{text: readableCopy, tone: toneDone}
}

// counted returns a count, with thousands separators, and its noun.
//
// Parameters:
//   - n: the count.
//   - one: the noun for one.
//   - many: the noun for any other count.
//
// Returns:
//   - string: such as "2 colors" or "1,046 tracks".
func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return thousands(n) + " " + many
}
