// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// importDialog is the Import M3U/PLS dialog, which the Radio view's i opens: the playlist's path,
// then the stations it holds, each with a check box, and Cancel and Import. The stations the
// Radio view lists already are marked and left unchecked.
//
// An importDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcomes back as messages for land.
type importDialog struct {
	// editor reads the playlist and adds the stations.
	editor StationEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// known holds the names and stream URLs of the stations added already.
	known map[string]bool
	// status is the status line.
	status form.Status
	// entries are the playlist's stations, in its order, once it has been read.
	entries []importEntry
	// path is the playlist's path.
	path form.Input
	// pos is the cursor on the stations and the first one shown.
	pos paging.Position
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of a call older than the last one is dropped.
	gen uint64
	// busy reports whether a read or an import is in flight.
	busy bool
}

// importEntry is one station of the playlist the Import dialog read.
type importEntry struct {
	// entry is the station's name and stream URL.
	entry stations.Entry
	// checked reports whether Import adds the station.
	checked bool
	// added reports whether the Radio view lists the station already.
	added bool
}

// playlistReadMsg delivers the stations of the playlist the Import dialog read, or why it could
// not be read.
type playlistReadMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner *importDialog
	// entries are the playlist's stations.
	entries []stations.Entry
	// gen is the read's number.
	gen uint64
}

// stationsImportedMsg delivers the outcome of the Import dialog's import. The stations added
// show in the Radio view whether the dialog still shows or not.
type stationsImportedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner *importDialog
	// tally counts the stations added and left out.
	tally stations.Tally
	// gen is the import's number.
	gen uint64
}

// Controls of the Import dialog, in focus order. The clicks on the stations count from
// importControls up.
const (
	// importFileControl is the File field.
	importFileControl = iota
	// importListControl is the list of stations.
	importListControl
	// importCancelControl is the Cancel button.
	importCancelControl
	// importConfirmControl is the Import button.
	importConfirmControl
	// importControls is how many controls take focus.
	importControls
)

// Keys and copy of the Import dialog, from the Import M3U/PLS board.
const (
	// importTitle is the dialog's title.
	importTitle = "Import M3U/PLS"
	// importFileCopy labels the playlist's path, as the Import theme dialog labels its file.
	importFileCopy = themeFileCopy
	// importCopy is the button that adds the checked stations.
	importCopy = "Import"
	// alreadyAddedCopy follows the count of the stations the Radio view lists already.
	alreadyAddedCopy = " already added"
	// readingCopy is the status line while the playlist is read.
	readingCopy = "Reading…"
	// importingCopy is the status line while the stations are added.
	importingCopy = "Importing…"
	// fileMissingCopy is the status line of a path that names no file.
	fileMissingCopy = "File not found"
	// noneCheckedCopy is the status line of an import with no station checked.
	noneCheckedCopy = "Check a station to import"
	// toggleAllKey checks every station not added yet, or unchecks them all once they are.
	toggleAllKey = "a"
)

// The outcomes of the Import dialog's calls name the dialog that asked.
var (
	_ dialog.Outcome   = playlistReadMsg{}
	_ dialog.Outcome   = stationsImportedMsg{}
	_ dialog.Dialog    = (*importDialog)(nil)
	_ dialog.GapLister = (*importDialog)(nil)
)

// newImportDialog returns the Import dialog with an empty path in focus.
//
// Parameters:
//   - editor: reads the playlist and adds the stations.
//   - run: turns work into a command that runs outside the update loop.
//   - listed: the stations the Radio view lists, which the dialog marks as added already.
//
// Returns:
//   - *importDialog: the dialog.
func newImportDialog(editor StationEditor, run runFunc, listed []radioStation) *importDialog {
	known := make(map[string]bool, len(listed)+len(listed))
	for i := range listed {
		known[listed[i].name], known[listed[i].url] = true, true
	}

	return &importDialog{
		editor: editor, run: run, known: known, status: form.Status{Text: "", Tone: form.ToneNone},
		path: form.NewInput(""), entries: nil, pos: paging.Position{Cursor: 0, Offset: 0},
		focus: form.Focus{At: importFileControl, Count: importControls}, gen: 0, busy: false,
	}
}

// Call returns the dialog that asked for a read of a playlist, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m playlistReadMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for an import of stations, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m stationsImportedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Click focuses the control at a place in the focus order and presses it when it is a button.
// A click on a station, counted from importControls, puts the cursor on it and checks or
// unchecks it.
//
// Parameters:
//   - at: the control's place in the focus order, or importControls and up for a station.
//
// Returns:
//   - tea.Cmd: the call the button starts, or nil.
//   - bool: whether the dialog closed.
func (d *importDialog) Click(at int) (tea.Cmd, bool) {
	switch {
	case at >= importControls && at-importControls < len(d.entries):
		d.focus.At = importListControl
		d.pos.Point(at-importControls, importRows, len(d.entries))
		d.toggle()

		return nil, false
	case at == importFileControl || at == importListControl:
		d.focus.At = at

		return nil, false
	case at == importCancelControl || at == importConfirmControl:
		d.focus.At = at

		return d.press()
	default:
		return nil, false
	}
}

// Key handles a key press: esc closes the dialog, and enter presses the control in focus. In
// the File field the keys edit the path, and enter reads the playlist. On the stations the list
// keys move the cursor, space checks or unchecks the station under it, a checks them all, and
// enter imports the checked ones. Tab and shift+tab move between the controls.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the call the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *importDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.At == importListControl:
		d.listKey(key)

		return nil, false
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == importFileControl:
		if !d.path.CursorKey(key) && d.path.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Land takes in the outcome of the dialog's read or import. A read that found stations lists
// them with the focus on them, checking every one the Radio view does not list yet. An import
// that succeeded closes the dialog.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *importDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case playlistReadMsg:
		d.busy = false

		if msg.err != nil {
			d.status = importStatus(msg.err)

			return nil, false, true
		}

		d.read(msg.entries)

		return nil, false, true
	case stationsImportedMsg:
		d.busy = false

		if msg.err == nil {
			return nil, true, true
		}

		d.status = status.Failed(msg.err)

		return nil, false, true
	default:
		return nil, false, mine
	}
}

// Paste puts pasted text into the File field while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *importDialog) Paste(text string) tea.Cmd {
	if d.focus.At == importFileControl {
		d.path.Insert(text)
	}

	return nil
}

// Release drops nothing, since the dialog holds no secret.
func (d *importDialog) Release() {}
