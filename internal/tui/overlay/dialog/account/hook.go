// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// formHook is a kind's own form, which the dialog that adds or edits a source of the kind shows
// in place of the fields the kind declares, until the code the form asked for shows alone. The
// dialog keeps the status line the form shows and writes, and makes the calls the form asks for.
type formHook interface {
	formDrawer
	formHandler
	// Open returns what the form starts as it opens, or nil.
	Open() tea.Cmd
	// Land takes in the outcome of a call the form started itself, and reports whether it was
	// one.
	Land(msg tea.Msg) bool
	// Submit returns the call the form asks for, or nil after it put its refusal in the status
	// line.
	Submit() *formRequest
	// Failed moves the focus to the form's action once its call failed.
	Failed()
	// Held returns what the form holds that the dialog opened again gets back, but its secrets.
	Held() any
	// Restore fills the form with what Held returned before.
	Restore(held any)
	// Release wipes the form's secrets as the dialog closes.
	Release()
}

// formDrawer draws a kind's own form.
type formDrawer interface {
	// Draw draws the form in the middle of area, titled title.
	Draw(cv *canvas.Canvas, area *layout.Rect, title string, pal *style.Palette)
	// Gaps returns the form's blank rows in the order a short area leaves them out.
	Gaps() []int
	// DrawOver draws what the form draws over its box as it shows, such as an open menu.
	DrawOver(cv *canvas.Canvas, area, box *layout.Rect, pal *style.Palette)
}

// formHandler takes the keys, clicks and pastes on a kind's own form.
type formHandler interface {
	// Key handles a key press.
	Key(key, text string) formPress
	// Click focuses or presses the control at a place in the focus order, as Key does.
	Click(at int) formPress
	// Paste puts pasted text into the field in focus.
	Paste(text string)
}

// formPress is what a key or a click on a kind's own form asks of the dialog.
type formPress struct {
	// submit reports whether the press asks for the form's call.
	submit bool
	// closed reports whether the press closed the dialog.
	closed bool
}

// formHost is what a kind's own form shares with the dialog that shows it.
type formHost struct {
	// status is the dialog's status line.
	status *form.Status
	// src is the source an edit edits, or nil for an add.
	src *signindialog.Source
	// deps is what the dialog calls outside itself.
	deps Deps
}

// formRequest is the call a kind's own form asks for.
type formRequest struct {
	// in is what the form gives the sign-in.
	in *signin.Inputs
	// method is the sign-in method.
	method string
	// name is the name an edit gives the source, or "" for an add.
	name string
	// code reports whether the sign-in shows a code to approve before the add or the save.
	code bool
}

// SecretsMsg asks for the secrets store a dialog's call needs to open, when the store did not
// answer or is locked. Once the store opens, it asks for the dialog to open again with what its
// own form held, as [Reopen] opens it.
type SecretsMsg struct {
	// Err is why the store did not open.
	Err error
	// held is what the dialog's own form held, or nil.
	held any
	// src is the source the dialog signed in to again or edited, as it opened on it, or nil for an
	// add.
	src *signindialog.Source
	// Key is the key of the source the dialog signed in to again or edited, or "" for an add.
	Key string
	// kind declares the dialog.
	kind Kind
	// mode is what the dialog did.
	mode mode
}

// Reopen returns the dialog a [SecretsMsg] asks for once the secrets store opens: the dialog that
// asked, as it opens for its mode, with what its own form held.
//
// Parameters:
//   - deps: the accounts the dialog calls, and how their calls run.
//   - msg: the ask.
//   - src: the source with the ask's key, by key and name, with its address and user, or nil for
//     an add.
//
// Returns:
//   - *Dialog: the dialog.
func Reopen(deps Deps, msg *SecretsMsg, src *signindialog.Source) *Dialog {
	var dlg *Dialog

	switch msg.mode {
	case modeEdit:
		dlg = NewEdit(deps, msg.kind, src)
	case modeSignIn:
		dlg = NewSignIn(deps, msg.kind, src)
	default:
		dlg = New(deps, msg.kind)
	}

	if dlg.own != nil && msg.held != nil {
		dlg.own.Restore(msg.held)
	}

	return dlg
}

// DrawOver draws what the kind's own form draws over the dialog's box, such as its open menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - box: the dialog's box as it shows, borders included.
//   - pal: the styles to draw with.
func (d *Dialog) DrawOver(cv *canvas.Canvas, area, box *layout.Rect, pal *style.Palette) {
	if d.ownShows() {
		d.own.DrawOver(cv, area, box, pal)
	}
}

// ownLanded hands the kind's own form the outcome of a call it started itself, such as its
// lookups as it opened.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was such an outcome.
func (d *Dialog) ownLanded(msg tea.Msg) bool {
	return d.own != nil && d.own.Land(msg)
}

// ownShows reports whether the kind's own form shows: in an add or an edit of a kind that has
// one, until the code it asked for shows alone.
//
// Returns:
//   - bool: whether it shows.
func (d *Dialog) ownShows() bool {
	return d.own != nil && !d.alone()
}

// ownPress makes the call a key or a click on the kind's own form asks for, unless one is in
// flight.
//
// Parameters:
//   - press: what the key or the click asks for.
//
// Returns:
//   - tea.Cmd: the call, or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) ownPress(press formPress) (tea.Cmd, bool) {
	closed := press.closed
	if !press.submit || d.busy {
		return nil, closed
	}

	req := d.own.Submit()
	if req == nil {
		return nil, closed
	}

	if req.code {
		// The save after the code's approval gives the source the name the form holds.
		d.name = form.NewInput(req.name)

		return d.startWith(req.method, req.in), closed
	}

	d.busy, d.gen = true, d.gen+1

	if d.mode == modeEdit {
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

		return d.runEdit(req.name, req.method, req.in), closed
	}

	d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}

	return d.runAdd(req.method, req.in), closed
}

// useForm gives the dialog the kind's own form, when the kind has one, for an add or for the edit
// of src.
//
// Parameters:
//   - src: the source an edit edits, or nil for an add.
func (d *Dialog) useForm(src *signindialog.Source) {
	if d.kind.newForm != nil {
		d.own = d.kind.newForm(&formHost{status: &d.status, src: src, deps: d.deps})
	}
}

// ownFailed moves the focus of the kind's own form to its action once a call failed.
func (d *Dialog) ownFailed() {
	if d.own != nil {
		d.own.Failed()
	}
}

// handOver hands a call whose secrets store did not answer, or is locked, to the flow that opens
// the store, which opens the dialog again once it does. The sign-in stops, and the status line
// is blank.
//
// Parameters:
//   - err: why the store did not open.
//
// Returns:
//   - tea.Cmd: the ask, which delivers a [SecretsMsg].
func (d *Dialog) handOver(err error) tea.Cmd {
	d.closeFlow()
	d.stopWait()

	d.status = form.Status{Text: "", Tone: form.ToneNone}

	msg := SecretsMsg{Err: err, held: nil, src: d.src, Key: d.key, kind: d.kind, mode: d.mode}
	if d.own != nil {
		msg.held = d.own.Held()
	}

	return func() tea.Msg { return msg }
}

// storeClosed reports whether a failure is the secrets store's, which the flow that opens the
// store fixes: a keyring that does not answer, or a secrets file that is locked or not there yet.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the store is closed.
func storeClosed(err error) bool {
	return errors.Is(err, secrets.ErrUnavailable) || errors.Is(err, secrets.ErrLocked) ||
		errors.Is(err, secrets.ErrNoFile)
}
