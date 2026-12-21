// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// readMsg delivers the stations of the playlist the Import dialog read, or why it could not be
// read.
type readMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// entries are the playlist's stations.
	entries []stations.Entry
	// gen is the read's number.
	gen uint64
}

// importedMsg delivers the outcome of the Import dialog's import. The stations added
// show in the Radio view whether the dialog still shows or not.
type importedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Tally counts the stations added and left out.
	Tally stations.Tally
	// Gen is the import's number in its dialog.
	Gen uint64
}

// The outcomes of the Import dialog's calls identify the dialog that asked.
var (
	_ dialog.Outcome = readMsg{}
	_ dialog.Outcome = importedMsg{}
)

// Call returns the dialog that asked for an import of stations, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m importedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a read of a playlist, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m readMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// checked returns the stations Import adds.
//
// Returns:
//   - []stations.Entry: the checked stations, in playlist order.
func (d *importDialog) checked() []stations.Entry {
	var picked []stations.Entry

	for i := range d.entries {
		if d.entries[i].checked {
			picked = append(picked, d.entries[i].entry)
		}
	}

	return picked
}

// importCmd starts adding the checked stations, unless a call is in flight. Before the playlist is
// read, it reads the playlist instead.
//
// Returns:
//   - tea.Cmd: the call, which delivers the import's outcome or the read's.
func (d *importDialog) importCmd() tea.Cmd {
	if d.entries == nil {
		return d.readCmd()
	}

	picked := d.checked()
	if len(picked) == 0 {
		d.status = form.Status{Text: noneCheckedCopy, Tone: form.ToneFailed}

		return nil
	}

	if d.busy {
		return nil
	}

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: importingCopy, Tone: form.ToneBusy}

	editor, gen := d.deps.Importer, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		tally, err := editor.ImportStations(ctx, picked)

		return importedMsg{Err: err, Owner: d, Tally: tally, Gen: gen}
	})
}

// read takes in the stations of the playlist, checked, except those the Radio view lists already,
// which are marked and unchecked. The status line counts them, and the focus moves to them.
//
// Parameters:
//   - found: the playlist's stations.
func (d *importDialog) read(found []stations.Entry) {
	d.entries = make([]row, 0, len(found))

	added := 0

	for _, entry := range found {
		known := d.known[entry.Name] || d.known[entry.URL]
		if known {
			added++
		}

		d.entries = append(d.entries, row{entry: entry, checked: !known, added: known})
	}

	text := format.Plural(len(found), "station")
	if added > 0 {
		text += style.Separator + format.Thousands(added) + alreadyAddedCopy
	}

	d.status = form.Status{Text: text, Tone: form.ToneDone}
	d.pos = paging.Position{Cursor: 0, Offset: 0, Free: false}
	d.focus.At = listControl
}

// readCmd starts reading the playlist the File field names, unless a call is in flight or the field
// is empty.
//
// Returns:
//   - tea.Cmd: the read, which delivers a readMsg, or nil.
func (d *importDialog) readCmd() tea.Cmd {
	if d.path.Empty() {
		d.status = form.Status{Text: status.MissingCopy + "file", Tone: form.ToneFailed}

		return nil
	}

	if d.busy {
		return nil
	}

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: readingCopy, Tone: form.ToneBusy}

	editor, path, gen := d.deps.Importer, d.path.Text(), d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		found, err := editor.ReadPlaylist(ctx, path)

		return readMsg{err: err, owner: d, entries: found, gen: gen}
	})
}

// toggle checks or unchecks the station under the cursor, unless the Radio view lists it already.
func (d *importDialog) toggle() {
	if d.pos.Cursor >= len(d.entries) || d.entries[d.pos.Cursor].added {
		return
	}

	d.entries[d.pos.Cursor].checked = !d.entries[d.pos.Cursor].checked
}

// toggleAll checks every station the Radio view does not list yet, or unchecks them all when they
// are all checked.
func (d *importDialog) toggleAll() {
	all := true

	for i := range d.entries {
		if !d.entries[i].added && !d.entries[i].checked {
			all = false
		}
	}

	for i := range d.entries {
		d.entries[i].checked = !all && !d.entries[i].added
	}
}

// importStatus returns the status line of a playlist that could not be read.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line, which gives a missing file in the dialog's words, or the
//     error's text.
func importStatus(err error) form.Status {
	if errors.Is(err, fs.ErrNotExist) {
		return form.Status{Text: fileMissingCopy, Tone: form.ToneFailed}
	}

	line := status.Failed(err)

	line.Text = strings.TrimSuffix(line.Text, ".")

	return line
}
