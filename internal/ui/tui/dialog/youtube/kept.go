// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// readClient reads the client ID an edited source keeps, for the Client ID field, outside the
// update loop.
//
// Returns:
//   - tea.Cmd: the read, which delivers a clientMsg, or nil outside an edit of a source
//     that keeps a Google sign-in.
func (d *Dialog) readClient() tea.Cmd {
	if d.editing == "" || !d.kept {
		return nil
	}

	accts, key := d.deps.Accounts, d.editing

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		id, err := accts.Kept(ctx, key, youtube.FieldClientID)

		return clientMsg{err: err, owner: d, id: id}
	})
}

// landClient fills the Client ID field with the client ID the source keeps, unless the user
// typed one first. A client ID that could not be read leaves the field as it is, and a save
// still uses the kept sign-in while no new client is typed.
//
// Parameters:
//   - msg: the client ID, or why it could not be read.
func (d *Dialog) landClient(msg *clientMsg) {
	if msg.err != nil {
		return
	}

	d.keptID = msg.id

	if d.clientID.Empty() {
		d.clientID = form.NewInput(msg.id.Reveal())
	}
}

// drawKeptSecret writes unchanged in text-dim in the empty Client secret field of a source that
// keeps a Google sign-in, away from the focus, as the Edit dialogs of the servers show a stored
// password.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - label: the Client secret label's place, whose row the field follows.
//   - pal: the styles to draw with.
func (d *Dialog) drawKeptSecret(cv *canvas.Canvas, label *layout.Rect, pal *style.Palette) {
	if !d.kept || !d.google || !d.clientSecret.Empty() || d.focus == secretControl {
		return
	}

	room := label.Width - form.TextInset - 1

	cv.Text(label.Col+form.TextInset, label.Row+1, canvas.Fit(form.UnchangedCopy, room),
		pal.Style(theme.TextDim, theme.SurfaceAlt, false), room)
}
