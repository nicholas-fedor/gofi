// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// listenBrainzDialog is the Link ListenBrainz dialog: the user token, masked, the outcome of the
// last link, and the control in focus. The token stays in its field only until the link takes
// it.
//
// A listenBrainzDialog holds no lock, so only the update loop may use it. Its link runs outside
// the loop and hands its outcome back as a message for land.
type listenBrainzDialog struct {
	// linker checks the token and stores it.
	linker ScrobbleLinker
	// run turns work into a command that runs outside the update loop.
	run runFunc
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

// listenBrainzLinkedMsg delivers the outcome of linking ListenBrainz.
type listenBrainzLinkedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *listenBrainzDialog
	// gen is the link's number.
	gen uint64
}

// Controls of the Link ListenBrainz dialog, in focus order.
const (
	// listenBrainzTokenControl is the User token field.
	listenBrainzTokenControl = iota
	// listenBrainzCancelControl is the Cancel button.
	listenBrainzCancelControl
	// listenBrainzLinkControl is the Link button.
	listenBrainzLinkControl
	// listenBrainzControls is how many controls take focus.
	listenBrainzControls
)

// Copy of the Link ListenBrainz dialog, from its board.
const (
	// listenBrainzTitle is the dialog's title.
	listenBrainzTitle = "Link ListenBrainz"
	// listenBrainzLeadCopy comes before the page that shows the token.
	listenBrainzLeadCopy = "Copy your user token from "
	// listenBrainzPageCopy is the page that shows the token.
	listenBrainzPageCopy = "listenbrainz.org/settings"
	// userTokenCopy labels the token.
	userTokenCopy = "User token"
	// userTokenWhatCopy names the token in the status line of a field left empty.
	userTokenWhatCopy = "user token"
	// linkCopy is the button that links the service.
	linkCopy = "Link"
	// badTokenCopy is the status line of a token ListenBrainz refused.
	badTokenCopy = "ListenBrainz refused the token"
)

// The Link ListenBrainz dialog is a flow dialog, and its link is an outcome of its own.
var (
	_ dialog.Dialog    = (*listenBrainzDialog)(nil)
	_ dialog.GapLister = (*listenBrainzDialog)(nil)
	_ dialog.Outcome   = listenBrainzLinkedMsg{}
)

// newListenBrainzDialog returns the dialog with an empty token in focus.
//
// Parameters:
//   - linker: checks the token and stores it.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *listenBrainzDialog: the dialog.
func newListenBrainzDialog(linker ScrobbleLinker, run runFunc) *listenBrainzDialog {
	return &listenBrainzDialog{
		linker: linker, run: run, status: form.Status{Text: "", Tone: form.ToneNone}, token: form.NewMaskedInput(),
		focus: form.Focus{At: listenBrainzTokenControl, Count: listenBrainzControls}, gen: 0, linking: false,
	}
}

// Call returns the dialog that asked for the link, and the link's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the link's number.
func (m listenBrainzLinkedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *listenBrainzDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= listenBrainzControls {
		return nil, false
	}

	d.focus.At = at
	if at == listenBrainzTokenControl {
		return nil, false
	}

	return d.press()
}

// Draw draws the dialog in the middle of area: the line that names the page that shows the
// token, the masked User token field, the status line, and Cancel and Link at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *listenBrainzDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, listenBrainzTitle, linkWidth, linkFormHeight(1), pal)
	at := d.focus.At

	signin.DrawLinkIntro(cv, &box, listenBrainzLeadCopy, listenBrainzPageCopy, "", pal)
	drawLinkForm(cv, &box, []form.Field{{
		Tag: dialog.ControlZone{Index: listenBrainzTokenControl}, Input: &d.token, Label: userTokenCopy,
		Focused: at == listenBrainzTokenControl,
	}}, &d.status, []form.Button{
		{
			Tag: dialog.ControlZone{Index: listenBrainzCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == listenBrainzCancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: listenBrainzLinkControl}, Label: linkCopy, Kind: form.ButtonPrimary,
			Focused: at == listenBrainzLinkControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as linkFormGaps gives them.
func (d *listenBrainzDialog) Gaps() []int {
	return linkFormGaps(1)
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter in
// the field or on Link links ListenBrainz, enter on Cancel and esc close the dialog, and every
// other key edits the token.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *listenBrainzDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == listenBrainzTokenControl:
		if !d.token.CursorKey(key) && d.token.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Land takes in the outcome of the link: a linked service closes the dialog and the Settings
// view reads the links again, and a failed link says why, a refused token in the dialog's own
// words.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command that tells the Settings view of the link, or nil.
//   - bool: whether the dialog closed.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *listenBrainzDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	linked, isLink := msg.(listenBrainzLinkedMsg)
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

	return scrobbleChanged(), true, true
}

// Paste puts pasted text into the token while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *listenBrainzDialog) Paste(text string) tea.Cmd {
	if d.focus.At == listenBrainzTokenControl {
		d.token.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release wipes the token, as the dialog closes.
func (d *listenBrainzDialog) Release() {
	d.token.Wipe()
}

// link starts linking ListenBrainz, unless a link is in flight or the token is empty. The token
// leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the link, which delivers a listenBrainzLinkedMsg, or nil.
func (d *listenBrainzDialog) link() tea.Cmd {
	if d.linking {
		return nil
	}

	if d.token.Empty() {
		d.status = form.Status{Text: status.MissingCopy + userTokenWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	token := d.token.Secret()
	d.token.Wipe()

	d.linking, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	linker, gen := d.linker, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		_, err := linker.LinkListenBrainz(ctx, token)

		return listenBrainzLinkedMsg{err: err, owner: d, gen: gen}
	})
}

// press presses the control in focus: the field and Link link ListenBrainz, and Cancel closes
// the dialog.
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *listenBrainzDialog) press() (tea.Cmd, bool) {
	if d.focus.At == listenBrainzCancelControl {
		return nil, true
	}

	return d.link(), false
}
