// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestKeep covers the save. An empty name is refused with the field it needs, and a name starts the
// save with the busy status line.
func TestKeep(t *testing.T) {
	t.Parallel()

	d, saved := testDialog(t, nil)

	assert.Nil(t, d.keep())
	assert.Equal(t, form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}, d.Status)

	d.Paste("Trip Hop")

	cmd := d.keep()
	assert.NotNil(t, cmd)
	assert.Equal(t, form.Status{Text: creatingCopy, Tone: form.ToneBusy}, d.Status)
	assert.Equal(t, savedMsg{err: nil, owner: d, name: "Trip Hop", gen: 1}, cmd())
	assert.Equal(t, []string{"Trip Hop"}, *saved)
}

// TestNameStatus covers the status lines of a name gofi did not keep. Another playlist has the
// name, gofi does not keep such a name, or the save failed some other way.
func TestNameStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, status.NameTakenCopy, nameStatus(playlists.ErrExists).Text)
	assert.Equal(t, badNameCopy, nameStatus(playlists.ErrBadName).Text)
	assert.Equal(t, form.ToneFailed, nameStatus(errors.New("disk full")).Tone)
}

// TestSavedCall covers a save's outcome returning the dialog that asked and the save's number.
func TestSavedCall(t *testing.T) {
	t.Parallel()

	d := newCreate(nameDeps{Save: nil, Done: nil, Run: nil})

	owner, gen := savedMsg{err: nil, owner: d, name: "", gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)
}
