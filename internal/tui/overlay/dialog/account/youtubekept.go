// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// clientMsg delivers the client ID an edited YouTube source keeps.
type clientMsg struct {
	// err is why it could not be read, or nil.
	err error
	// owner is the form that asked, which alone takes it.
	owner any
	// id is the client ID.
	id secrets.Secret
}

// readClient reads the client ID an edited source keeps, for the Client ID field, outside the
// update loop.
//
// Returns:
//   - tea.Cmd: the read, which delivers a clientMsg, or nil outside an edit of a source
//     that keeps a Google sign-in.
func (f *youTubeForm) readClient() tea.Cmd {
	if f.editing == "" || !f.kept {
		return nil
	}

	accts, key := f.deps.Accounts, f.editing

	return f.deps.Run(func(ctx context.Context) tea.Msg {
		id, err := accts.Kept(ctx, key, youtubekind.FieldClientID)

		return clientMsg{err: err, owner: f, id: id}
	})
}

// landClient fills the Client ID field with the client ID the source keeps, unless the user
// typed one first. A client ID that could not be read leaves the field as it is, and a save
// still uses the kept sign-in while no new client is typed.
//
// Parameters:
//   - msg: the client ID, or why it could not be read.
func (f *youTubeForm) landClient(msg *clientMsg) {
	if msg.err != nil {
		return
	}

	f.keptID = msg.id

	if f.clientID.Empty() {
		f.clientID = form.NewInput(msg.id.Reveal())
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
func (f *youTubeForm) drawKeptSecret(cv *canvas.Canvas, label *layout.Rect, pal *style.Palette) {
	if !f.kept || !f.google || !f.clientSecret.Empty() || f.focus == secretControl {
		return
	}

	room := label.Width - form.TextInset - 1

	cv.Text(label.Col+form.TextInset, label.Row+1, canvas.Fit(form.UnchangedCopy, room),
		pal.Style(theme.TextDim, theme.SurfaceAlt, false), room)
}
