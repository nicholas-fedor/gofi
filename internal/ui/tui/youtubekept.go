// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// youtubeClientMsg delivers the client ID an edited YouTube source keeps.
type youtubeClientMsg struct {
	// err is why it could not be read, or nil.
	err error
	// owner is the dialog that asked, which alone takes it.
	owner *youtubeDialog
	// id is the client ID.
	id secrets.Secret
}

// readClient reads the client ID an edited source keeps, for the Client ID field, outside the
// update loop.
//
// Returns:
//   - tea.Cmd: the read, which delivers a youtubeClientMsg, or nil outside an edit of a source
//     that keeps a Google sign-in.
func (d *youtubeDialog) readClient() tea.Cmd {
	if d.editing == "" || !d.kept {
		return nil
	}

	adder, key := d.adder, d.editing

	return d.run(func(ctx context.Context) tea.Msg {
		id, err := adder.YouTubeClient(ctx, key)

		return youtubeClientMsg{err: err, owner: d, id: id}
	})
}

// landClient fills the Client ID field with the client ID the source keeps, unless the user
// typed one first. A client ID that could not be read leaves the field as it is, and a save
// still uses the kept sign-in while no new client is typed.
//
// Parameters:
//   - msg: the client ID, or why it could not be read.
func (d *youtubeDialog) landClient(msg *youtubeClientMsg) {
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
func (d *youtubeDialog) drawKeptSecret(cv *canvas.Canvas, label *layout.Rect, pal *style.Palette) {
	if !d.kept || !d.google || !d.clientSecret.Empty() || d.focus == youtubeSecretControl {
		return
	}

	room := label.Width - form.TextInset - 1

	cv.Text(label.Col+form.TextInset, label.Row+1, canvas.Fit(form.UnchangedCopy, room),
		pal.Style(theme.TextDim, theme.SurfaceAlt, false), room)
}
