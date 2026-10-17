// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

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

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *importDialog) Gaps() []int {
	buttons := importStatusRow + form.StatusToButtons

	return []int{buttons - 1, 1, importStatusRow + 1, buttons + 1, importListTop - 1, importStatusRow - 1}
}

// importCmd starts adding the checked stations, unless a call is in flight. Before the playlist
// is read, it reads the playlist instead.
//
// Returns:
//   - tea.Cmd: the call, which delivers a stationsImportedMsg or a playlistReadMsg, or nil.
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

	editor, gen := d.editor, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		tally, err := editor.ImportStations(ctx, picked)

		return stationsImportedMsg{err: err, owner: d, tally: tally, gen: gen}
	})
}

// listKey handles a key press while the stations have focus: the list keys move the cursor,
// space checks or unchecks the station under it, a checks them all or unchecks them all, and tab
// and shift+tab move the focus on.
//
// Parameters:
//   - key: the key press.
func (d *importDialog) listKey(key string) {
	switch {
	case key == keymap.Toggle:
		d.toggle()
	case key == toggleAllKey:
		d.toggleAll()
	case key == keymap.NextFocus || key == keymap.PrevFocus:
		d.focus.Move(key)
	case paging.Moves(key):
		d.pos.Cursor = paging.Moved(d.pos.Cursor, len(d.entries), importRows, key)
		d.pos.Offset = paging.Scrolled(d.pos.Offset, d.pos.Cursor, importRows, len(d.entries))
	default:
		// Other keys do nothing on the stations.
	}
}

// press presses the control in focus: the File field reads the playlist, the stations and
// Import import the checked ones, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the call the control starts, or nil.
//   - bool: whether the dialog closed.
func (d *importDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case importFileControl:
		return d.readCmd(), false
	case importListControl, importConfirmControl:
		return d.importCmd(), false
	case importCancelControl:
		return nil, true
	default:
		return nil, false
	}
}

// read takes in the stations of the playlist: each the Radio view lists already is marked and
// unchecked, and the rest are checked. The status line counts them, and the focus moves to them.
//
// Parameters:
//   - found: the playlist's stations.
func (d *importDialog) read(found []stations.Entry) {
	d.entries = make([]importEntry, 0, len(found))

	added := 0

	for _, entry := range found {
		known := d.known[entry.Name] || d.known[entry.URL]
		if known {
			added++
		}

		d.entries = append(d.entries, importEntry{entry: entry, checked: !known, added: known})
	}

	text := format.Plural(len(found), "station")
	if added > 0 {
		text += style.Separator + format.Thousands(added) + alreadyAddedCopy
	}

	d.status = form.Status{Text: text, Tone: form.ToneDone}
	d.pos = paging.Position{Cursor: 0, Offset: 0}
	d.focus.At = importListControl
}

// readCmd starts reading the playlist the File field names, unless a call is in flight or the
// field is empty.
//
// Returns:
//   - tea.Cmd: the read, which delivers a playlistReadMsg, or nil.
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

	editor, path, gen := d.editor, d.path.Text(), d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		found, err := editor.ReadPlaylist(ctx, path)

		return playlistReadMsg{err: err, owner: d, entries: found, gen: gen}
	})
}

// toggle checks or unchecks the station under the cursor, unless the Radio view lists it
// already.
func (d *importDialog) toggle() {
	if d.pos.Cursor >= len(d.entries) || d.entries[d.pos.Cursor].added {
		return
	}

	d.entries[d.pos.Cursor].checked = !d.entries[d.pos.Cursor].checked
}

// toggleAll checks every station the Radio view does not list yet, or unchecks them all when
// they are all checked.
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
//   - form.Status: the status line: a missing file in the dialog's words, or the error's text.
func importStatus(err error) form.Status {
	if errors.Is(err, fs.ErrNotExist) {
		return form.Status{Text: fileMissingCopy, Tone: form.ToneFailed}
	}

	line := status.Failed(err)

	line.Text = strings.TrimSuffix(line.Text, ".")

	return line
}
