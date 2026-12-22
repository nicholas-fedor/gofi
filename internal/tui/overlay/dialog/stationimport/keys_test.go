// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// deps returns the dialog's dependencies over importer, with its calls run at once.
//
// Parameters:
//   - t: the test.
//   - importer: the importer.
//
// Returns:
//   - importDeps: the dependencies.
func deps(t *testing.T, importer Importer) importDeps {
	t.Helper()

	return importDeps{Importer: importer, Run: designtest.Run(t)}
}

// typeInto types text into the dialog one key press at a time.
//
// Parameters:
//   - d: the dialog.
//   - text: the text.
func typeInto(d *importDialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// readBoardPlaylist returns the Import dialog and its editor, with the board's playlist read. The
// dialog knows the two of the playlist's stations that the Radio board lists.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *importDialog: the dialog.
//   - *radio.Stations: the editor.
func readBoardPlaylist(t *testing.T) (*importDialog, *radio.Stations) {
	t.Helper()

	editor := radio.NewStations()
	editor.Playlist = radio.ImportPlaylist()

	d := newDialog(deps(t, editor), radio.ImportPlaylist()[4:])
	typeInto(d, radio.ImportPath)

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: readingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	require.False(t, closed)

	return d, editor
}

// TestDialogKey covers the File field:
//   - typing and pasting the path.
//   - an edit clearing the status line.
//   - the focus keys.
//   - esc and Cancel closing the dialog.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, radio.NewStations()), nil)

	typeInto(d, "~/radio")
	d.Paste(".m3u")
	assert.Equal(t, "~/radio.m3u", d.path.Text())

	d.status = form.Status{Text: noneCheckedCopy, Tone: form.ToneFailed}
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	d.Key(keymap.Down, "")
	assert.Equal(t, listControl, d.focus.At)
	assert.Nil(t, d.Paste("x"), "a paste off the field lands nowhere")
	assert.Equal(t, "~/radio.m3", d.path.Text())

	d.Key(keymap.NextFocus, "")
	d.Key("x", "x")
	assert.Equal(t, cancelControl, d.focus.At, "a key no control takes does nothing")

	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)
	d.Release()
}

// TestDialogKeyToggles covers the check boxes:
//   - space checks and unchecks the station under the cursor.
//   - a station the Radio view lists refuses a check.
//   - a unchecks every station and checks them again.
func TestDialogKeyToggles(t *testing.T) {
	t.Parallel()

	d, _ := readBoardPlaylist(t)

	d.Key(keymap.Space, " ")
	assert.False(t, d.entries[0].checked)

	d.Key(keymap.Space, " ")
	assert.True(t, d.entries[0].checked)

	d.Key("G", "G")
	d.Key(keymap.Space, " ")
	assert.False(t, d.entries[5].checked, "a station listed already stays unchecked")

	d.Key(keymap.ToggleAll, "a")
	assert.Empty(t, d.checked(), "a unchecks every station once they are all checked")

	d.Key(keymap.ToggleAll, "a")
	assert.Len(t, d.checked(), 4)

	d.Key(keymap.NextFocus, "")
	assert.Equal(t, cancelControl, d.focus.At)
}

// TestDialogScroll covers the wheel over the dialog. Each step moves the cursor among the stations,
// even while the focus is on another control, and stops at the first and the last station.
func TestDialogScroll(t *testing.T) {
	t.Parallel()

	d, _ := readBoardPlaylist(t)
	d.Key(keymap.NextFocus, "")
	require.NotEqual(t, listControl, d.focus.At)

	assert.Nil(t, d.Scroll(keymap.Down))
	d.Scroll(keymap.Down)
	assert.Equal(t, 2, d.pos.Cursor)

	for range len(d.entries) {
		d.Scroll(keymap.Down)
	}

	assert.Equal(t, len(d.entries)-1, d.pos.Cursor)

	for range len(d.entries) {
		d.Scroll(keymap.Up)
	}

	assert.Equal(t, 0, d.pos.Cursor)
}
