// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// readBoardPlaylist returns the Import dialog over the Radio board's stations with the board's
// playlist read, and its editor.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *importDialog: the dialog.
//   - *fakeEditor: the editor.
func readBoardPlaylist(t *testing.T) (*importDialog, *fakeEditor) {
	t.Helper()

	editor := newFakeEditor()
	editor.playlist = importBoardPlaylist()

	d := newImportDialog(editor, testRun(t), radioBoardStations())
	typeKeys(d, importBoardPath)

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: readingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	require.False(t, closed)

	return d, editor
}

// TestImportRead covers reading the playlist the File field names: the path as typed, the
// stations listed with the ones the Radio view lists marked and unchecked, the status line
// counting them, and the focus moving to the stations.
func TestImportRead(t *testing.T) {
	t.Parallel()

	d, editor := readBoardPlaylist(t)

	assert.Equal(t, []string{importBoardPath}, editor.reads)
	assert.Equal(t, form.Status{Text: "6 stations · 2 already added", Tone: form.ToneDone}, d.status)
	assert.Equal(t, importListControl, d.focus.At)
	require.Len(t, d.entries, 6)

	for i, want := range []bool{true, true, true, true, false, false} {
		assert.Equal(t, want, d.entries[i].checked, d.entries[i].entry.Name)
		assert.Equal(t, !want, d.entries[i].added, d.entries[i].entry.Name)
	}
}

// TestImportToggles covers space checking and unchecking the station under the cursor, a station
// the Radio view lists refusing a check, and a unchecking every station and checking them again.
func TestImportToggles(t *testing.T) {
	t.Parallel()

	d, _ := readBoardPlaylist(t)

	d.Key(keymap.Space, " ")
	assert.False(t, d.entries[0].checked)

	d.Key(keymap.Space, " ")
	assert.True(t, d.entries[0].checked)

	d.Key("G", "G")
	d.Key(keymap.Space, " ")
	assert.False(t, d.entries[5].checked, "a station listed already stays unchecked")

	d.Key(toggleAllKey, "a")
	assert.Empty(t, d.checked(), "a unchecks every station once they are all checked")

	d.Key(toggleAllKey, "a")
	assert.Len(t, d.checked(), 4)

	d.Key(keymap.NextFocus, "")
	assert.Equal(t, importCancelControl, d.focus.At)
}

// TestImportImports covers enter on the stations importing the checked ones, the dialog closing
// once they are added, and the outcome of an older import being dropped.
func TestImportImports(t *testing.T) {
	t.Parallel()

	d, editor := readBoardPlaylist(t)

	d.Key(keymap.Down, "")
	d.Key(keymap.Space, " ")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: importingCopy, Tone: form.ToneBusy}, d.status)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an import in flight is not started twice")

	msg := cmd()

	_, _, ok := d.Land(stationsImportedMsg{err: nil, owner: d, tally: stations.Tally{}, gen: d.gen - 1})
	assert.True(t, ok, "an older import's outcome is the dialog's")

	_, closed, ok = d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)

	require.Len(t, editor.imported, 1)
	assert.Len(t, editor.imported[0], 3, "the unchecked station is left out")
	assert.Equal(t, "SomaFM · Secret Agent", editor.imported[0][0].Name)
}

// TestImportFailures covers an empty path, an import with nothing checked, and an import the
// editor refuses, which keeps the dialog open with the reason.
func TestImportFailures(t *testing.T) {
	t.Parallel()

	editor := newFakeEditor()
	d := newImportDialog(editor, testRun(t), nil)

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the file", Tone: form.ToneFailed}, d.status)

	d, editor = readBoardPlaylist(t)
	d.Key(toggleAllKey, "a")

	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: noneCheckedCopy, Tone: form.ToneFailed}, d.status)

	d.Key(toggleAllKey, "a")

	editor.importErr = stations.ErrBadURL
	cmd, _ = d.Key(keymap.Enter, "")
	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.status.Tone)
}

// TestImportFieldKeys covers the File field: typing and pasting the path, editing clearing the
// status line, the focus keys, and esc and Cancel closing the dialog.
func TestImportFieldKeys(t *testing.T) {
	t.Parallel()

	d := newImportDialog(newFakeEditor(), testRun(t), nil)

	typeKeys(d, "~/radio")
	d.Paste(".m3u")
	assert.Equal(t, "~/radio.m3u", d.path.Text())

	d.status = form.Status{Text: noneCheckedCopy, Tone: form.ToneFailed}
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	d.Key(keymap.Down, "")
	assert.Equal(t, importListControl, d.focus.At)
	assert.Nil(t, d.Paste("x"), "a paste off the field lands nowhere")
	assert.Equal(t, "~/radio.m3", d.path.Text())

	d.Key(keymap.NextFocus, "")
	d.Key("x", "x")
	assert.Equal(t, importCancelControl, d.focus.At, "a key no control takes does nothing")

	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)
	d.Release()
}

// TestImportClicks covers a click on a station checking or unchecking it, one on the field
// focusing it, one on Import importing, and one past the controls doing nothing.
func TestImportClicks(t *testing.T) {
	t.Parallel()

	d, _ := readBoardPlaylist(t)

	_, closed := d.Click(importControls + 2)
	assert.False(t, closed)
	assert.Equal(t, 2, d.pos.Cursor)
	assert.False(t, d.entries[2].checked)

	d.Click(importFileControl)
	assert.Equal(t, importFileControl, d.focus.At)

	cmd, closed := d.Click(importConfirmControl)
	assert.False(t, closed)
	assert.NotNil(t, cmd)

	cmd, closed = d.Click(importControls + len(d.entries))
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(importCancelControl)
	assert.True(t, closed)
}
