// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// keep saves the name outside the update loop, unless it is empty.
//
// Returns:
//   - tea.Cmd: the save, which delivers a savedMsg, or nil.
func (d *Dialog) keep() tea.Cmd {
	if d.name.Empty() {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.gen++

	d.status = form.Status{Text: d.busy, Tone: form.ToneBusy}

	name, gen, save := d.name.Text(), d.gen, d.deps.Save

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		return savedMsg{err: save(ctx, name), owner: d, name: name, gen: gen}
	})
}

// nameStatus returns the status line of a name gofi did not keep: one another playlist has, one
// it does not keep, or the failure.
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
