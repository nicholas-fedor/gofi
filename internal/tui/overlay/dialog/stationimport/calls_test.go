// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"fmt"
	"io/fs"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// errRefusedURL is a refusal like the one the stations library gives for a stream URL it does
// not take.
var errRefusedURL = refusal.New("stream URL must start with http:// or https://")

// TestImportStatus covers the status line of a playlist that could not be read. A file that is not
// there reads in the dialog's words, and any other failure gives its reason.
func TestImportStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, form.Status{Text: fileMissingCopy, Tone: form.ToneFailed},
		importStatus(fmt.Errorf("open the playlist: %w", fs.ErrNotExist)))
	assert.Equal(t, form.Status{Text: "The playlist holds no stream URLs", Tone: form.ToneFailed},
		importStatus(stations.ErrNoEntries))
}

// TestReadCmdFails covers the reads that fail and the reads Import starts:
//   - a read the editor fails keeps the dialog on the File field with the reason.
//   - Import before a read reads the playlist.
//   - a read in flight is not started twice.
func TestReadCmdFails(t *testing.T) {
	t.Parallel()

	editor := radio.NewStations()
	editor.ReadErr = fs.ErrNotExist

	d := newDialog(deps(t, editor), nil)
	d.path = form.NewInput("~/missing.m3u")

	cmd, _ := d.Click(importControl)
	assert.NotNil(t, cmd, "Import before a read reads the playlist")

	again, _ := d.Click(importControl)
	assert.Nil(t, again, "a read in flight is not started twice")

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: fileMissingCopy, Tone: form.ToneFailed}, d.status)
	assert.Nil(t, d.entries)

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestReadCmd covers reading the playlist the File field names:
//   - the path is read as typed.
//   - the stations are listed, with the ones the Radio view lists marked and unchecked.
//   - the status line counts them.
//   - the focus moves to the stations.
func TestReadCmd(t *testing.T) {
	t.Parallel()

	d, editor := readBoardPlaylist(t)

	assert.Equal(t, []string{radio.ImportPath}, editor.Reads)
	assert.Equal(t, form.Status{Text: "6 stations · 2 already added", Tone: form.ToneDone}, d.status)
	assert.Equal(t, listControl, d.focus.At)
	require.Len(t, d.entries, 6)

	for i, want := range []bool{true, true, true, true, false, false} {
		assert.Equal(t, want, d.entries[i].checked, d.entries[i].entry.Name)
		assert.Equal(t, !want, d.entries[i].added, d.entries[i].entry.Name)
	}
}

// TestImportCmd covers enter on the stations importing the checked ones, which closes the dialog
// once they are added. The outcome of an older import is dropped.
func TestImportCmd(t *testing.T) {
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

	_, _, ok := d.Land(importedMsg{Err: nil, Owner: d, Tally: stations.Tally{Added: 0, Skipped: 0}, Gen: d.gen - 1})
	assert.True(t, ok, "an older import's outcome is the dialog's")

	_, closed, ok = d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)

	require.Len(t, editor.Imported, 1)
	assert.Len(t, editor.Imported[0], 3, "the unchecked station is left out")
	assert.Equal(t, "SomaFM · Secret Agent", editor.Imported[0][0].Name)
}

// TestImportCmdFails covers an empty path and an import with nothing checked, and an import the
// editor refuses. The dialog is still open with the reason.
func TestImportCmdFails(t *testing.T) {
	t.Parallel()

	editor := radio.NewStations()
	d := newDialog(deps(t, editor), nil)

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the file", Tone: form.ToneFailed}, d.status)

	d, editor = readBoardPlaylist(t)
	d.Key(keymap.ToggleAll, "a")

	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: noneCheckedCopy, Tone: form.ToneFailed}, d.status)

	d.Key(keymap.ToggleAll, "a")

	editor.ImportErr = errRefusedURL
	cmd, _ = d.Key(keymap.Enter, "")
	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.status.Tone)
}

// TestCalls covers the read's and the import's outcomes returning the dialog that asked and the
// call's number.
func TestCalls(t *testing.T) {
	t.Parallel()

	d := newDialog(importDeps{Importer: nil, Run: nil}, nil)

	owner, gen := readMsg{err: nil, owner: d, entries: nil, gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)

	owner, gen = importedMsg{Err: nil, Owner: d, Tally: stations.Tally{Added: 0, Skipped: 0}, Gen: 4}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(4), gen)
}
