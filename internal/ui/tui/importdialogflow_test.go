// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestImportStatus covers the status line of a playlist that could not be read: a file that is
// not there in the dialog's words, and the reason of any other failure.
func TestImportStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, form.Status{Text: fileMissingCopy, Tone: form.ToneFailed},
		importStatus(fmt.Errorf("open the playlist: %w", fs.ErrNotExist)))
	assert.Equal(t, form.Status{Text: "The playlist holds no stream URLs", Tone: form.ToneFailed},
		importStatus(stations.ErrNoEntries))
}

// TestImportReadFailure covers a read the editor fails keeping the dialog on the File field with
// the reason, Import before a read reading the playlist, and a read in flight not started twice.
func TestImportReadFailure(t *testing.T) {
	t.Parallel()

	editor := newFakeEditor()
	editor.readErr = fs.ErrNotExist

	d := newImportDialog(editor, testRun(t), nil)
	d.path = form.NewInput("~/missing.m3u")

	cmd, _ := d.Click(importConfirmControl)
	assert.NotNil(t, cmd, "Import before a read reads the playlist")

	again, _ := d.Click(importConfirmControl)
	assert.Nil(t, again, "a read in flight is not started twice")

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: fileMissingCopy, Tone: form.ToneFailed}, d.status)
	assert.Nil(t, d.entries)

	_, _, ok = d.Land(stateMsg{})
	assert.False(t, ok)
}
