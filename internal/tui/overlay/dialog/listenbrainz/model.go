// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Linker checks the ListenBrainz user tokens the dialog is given and stores them. Its calls run
// outside the update loop, and a token goes only to the secrets store.
type Linker interface {
	// Begin starts a sign-in to service with method and what the user gave.
	Begin(ctx context.Context, service, method string, in *signin.Inputs) (signin.Flow, error)
	// Link finishes a sign-in to service, stores it and returns the account's name.
	Link(ctx context.Context, service string, flow signin.Flow) (string, error)
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Linker checks the token and stores it.
	Linker Linker
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Link ListenBrainz dialog. It holds the user token, masked, and the outcome of the
// last link. It also holds the control in focus. The token stays in its field only until the
// link takes it.
//
// A Dialog holds no lock, so only the update loop may use it. Its link runs outside the loop and
// hands its outcome back as a message for Land.
type Dialog struct {
	// deps checks the token and stores it.
	deps Deps
	// status is the status line.
	status form.Status
	// token is the user token, masked.
	token form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the links, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// linking reports whether a link is in flight.
	linking bool
}

// Controls of the Link ListenBrainz dialog in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order.
const (
	// TokenControl is the User token field.
	TokenControl = iota
	// CancelControl is the Cancel button.
	CancelControl
	// LinkControl is the Link button.
	LinkControl
	// Controls is how many controls take focus.
	Controls
)

// Copy of the Link ListenBrainz dialog, from its board.
const (
	// title is the dialog's title.
	title = "Link ListenBrainz"
	// leadCopy comes before the page that shows the token.
	leadCopy = "Copy your user token from "
	// pageCopy is the page that shows the token.
	pageCopy = "listenbrainz.org/settings"
	// userTokenCopy labels the token.
	userTokenCopy = "User token"
	// userTokenWhatCopy names the token in the status line of a field left empty.
	userTokenWhatCopy = "user token"
	// linkCopy is the button that links the service.
	linkCopy = "Link"
	// badTokenCopy is the status line of a token ListenBrainz refused.
	badTokenCopy = "ListenBrainz refused the token"
)

// The Link ListenBrainz dialog is an open dialog that names its blank rows.
var (
	_ dialog.Dialog = (*Dialog)(nil)
	_ box.GapLister = (*Dialog)(nil)
)

// New returns the dialog with an empty token in focus.
//
// Parameters:
//   - deps: the linker that checks the token and stores it, and how its calls run.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, status: form.Status{Text: "", Tone: form.ToneNone}, token: form.NewMaskedInput(),
		focus: form.Focus{At: TokenControl, Count: Controls}, gen: 0, linking: false,
	}
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
}

// Land takes in the outcome of the link. A linked service closes the dialog, and the Settings
// view reads the links again. A failed link says why. A refused token says so in the dialog's
// own words.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command that delivers a [signindialog.LinkedMsg], or nil.
//   - bool: whether the dialog closed.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	linked, isLink := msg.(linkedMsg)
	if !isLink {
		return nil, false, false
	}

	d.linking = false

	if linked.err != nil {
		d.status = status.Failed(linked.err)
		if errors.Is(linked.err, listenbrainz.ErrBadToken) {
			d.status.Text = badTokenCopy
		}

		return nil, false, true
	}

	return func() tea.Msg { return signindialog.LinkedMsg{} }, true, true
}

// Release wipes the token, as the dialog closes.
func (d *Dialog) Release() {
	d.token.Wipe()
}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}
