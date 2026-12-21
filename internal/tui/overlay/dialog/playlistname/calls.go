// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// savedMsg delivers how a name dialog's save went.
type savedMsg struct {
	// err is why the name was not kept, or nil.
	err error
	// owner is the dialog that asked.
	owner any
	// name is the name as the dialog sent it.
	name string
	// gen is the save's number.
	gen uint64
}

// A save identifies the dialog that asked.
var _ dialog.Outcome = savedMsg{}

// keep saves the name outside the update loop, unless it is empty.
//
// Returns:
//   - tea.Cmd: the save, which delivers a savedMsg, or nil.
func (d *nameDialog) keep() tea.Cmd {
	if d.Input.Empty() {
		d.Status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.gen++

	d.Status = form.Status{Text: d.busy, Tone: form.ToneBusy}

	name, gen, save := d.Input.Text(), d.gen, d.deps.Save

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		return savedMsg{err: save(ctx, name), owner: d, name: name, gen: gen}
	})
}

// nameStatus returns the status line of a name gofi did not keep. Another playlist has the name,
// gofi does not keep such a name, or the save failed.
//
// Parameters:
//   - err: why the name was not kept.
//
// Returns:
//   - form.Status: the status line.
func nameStatus(err error) form.Status {
	switch {
	case errors.Is(err, playlists.ErrExists):
		return form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}
	case errors.Is(err, playlists.ErrBadName):
		return form.Status{Text: badNameCopy, Tone: form.ToneFailed}
	default:
		return status.Failed(err)
	}
}

// Call returns the dialog that asked for the save, and the save's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the save's number.
func (m savedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
