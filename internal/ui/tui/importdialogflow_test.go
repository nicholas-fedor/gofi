// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestImportStatus covers the status line of a playlist that could not be read: a file that is
// not there in the dialog's words, and the reason of any other failure.
func TestImportStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, flowStatus{text: fileMissingCopy, tone: toneFailed},
		importStatus(fmt.Errorf("open the playlist: %w", fs.ErrNotExist)))
	assert.Equal(t, flowStatus{text: "The playlist holds no stream URLs", tone: toneFailed},
		importStatus(stations.ErrNoEntries))
}

// TestImportReadFailure covers a read the editor fails keeping the dialog on the File field with
// the reason, Import before a read reading the playlist, and a read in flight not started twice.
func TestImportReadFailure(t *testing.T) {
	t.Parallel()

	editor := newFakeEditor()
	editor.readErr = fs.ErrNotExist

	d := newImportDialog(editor, testRun(t), nil)
	d.path = newTextField("~/missing.m3u")

	cmd, _ := d.click(importConfirmControl)
	assert.NotNil(t, cmd, "Import before a read reads the playlist")

	again, _ := d.click(importConfirmControl)
	assert.Nil(t, again, "a read in flight is not started twice")

	_, closed, ok := d.land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: fileMissingCopy, tone: toneFailed}, d.status)
	assert.Nil(t, d.entries)

	_, _, ok = d.land(stateMsg{})
	assert.False(t, ok)
}
