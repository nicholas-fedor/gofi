// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
	status flowStatus
	// token is the user token, masked.
	token textField
	// focus is the control in focus.
	focus focusRing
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
	_ flowDialog = (*listenBrainzDialog)(nil)
	_ outcome    = listenBrainzLinkedMsg{}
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
		linker: linker, run: run, status: flowStatus{text: "", tone: toneNone}, token: newMaskedField(),
		focus: focusRing{at: listenBrainzTokenControl, count: listenBrainzControls}, gen: 0, linking: false,
	}
}

// call returns the dialog that asked for the link, and the link's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the link's number.
func (m listenBrainzLinkedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *listenBrainzDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= listenBrainzControls {
		return nil, false
	}

	d.focus.at = at
	if at == listenBrainzTokenControl {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog in the middle of area: the line that names the page that shows the
// token, the masked User token field, the status line, and Cancel and Link at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *listenBrainzDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := drawFlowDialog(cv, area, listenBrainzTitle, linkWidth, linkFormHeight(1), pal)
	at := d.focus.at

	drawLinkIntro(cv, &box, listenBrainzLeadCopy, listenBrainzPageCopy, "", pal)
	drawLinkForm(cv, &box, []formField{{
		tag: formZone{index: listenBrainzTokenControl}, field: &d.token, label: userTokenCopy,
		focused: at == listenBrainzTokenControl,
	}}, &d.status, []button{
		{
			tag: formZone{index: listenBrainzCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: at == listenBrainzCancelControl,
		},
		{
			tag: formZone{index: listenBrainzLinkControl}, label: linkCopy, kind: buttonPrimary,
			focused: at == listenBrainzLinkControl,
		},
	}, pal)
}

// gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as linkFormGaps gives them.
func (d *listenBrainzDialog) gaps() []int {
	return linkFormGaps(1)
}

// key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter in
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
func (d *listenBrainzDialog) key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.move(key):
		return nil, false
	case d.focus.at == listenBrainzTokenControl:
		if !d.token.cursorKey(key) && d.token.edit(key, text) {
			d.status = flowStatus{text: "", tone: toneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// land takes in the outcome of the link: a linked service closes the dialog and the Settings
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
func (d *listenBrainzDialog) land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	linked, isLink := msg.(listenBrainzLinkedMsg)
	if !isLink {
		return nil, false, false
	}

	d.linking = false

	if linked.err != nil {
		d.status = failedStatus(linked.err)
		if errors.Is(linked.err, listenbrainz.ErrBadToken) {
			d.status.text = badTokenCopy
		}

		return nil, false, true
	}

	return scrobbleChanged(), true, true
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

	if d.token.empty() {
		d.status = flowStatus{text: missingCopy + userTokenWhatCopy, tone: toneFailed}

		return nil
	}

	token := d.token.secret()
	d.token.wipe()

	d.linking, d.gen = true, d.gen+1
	d.status = flowStatus{text: connectingCopy, tone: toneBusy}

	linker, gen := d.linker, d.gen

	return d.run(func(ctx context.Context) tea.Msg {
		_, err := linker.LinkListenBrainz(ctx, token)

		return listenBrainzLinkedMsg{err: err, owner: d, gen: gen}
	})
}

// paste puts pasted text into the token while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *listenBrainzDialog) paste(text string) tea.Cmd {
	if d.focus.at == listenBrainzTokenControl {
		d.token.insert(text)

		d.status = flowStatus{text: "", tone: toneNone}
	}

	return nil
}

// press presses the control in focus: the field and Link link ListenBrainz, and Cancel closes
// the dialog.
//
// Returns:
//   - tea.Cmd: the link, or nil.
//   - bool: whether the dialog closed.
func (d *listenBrainzDialog) press() (tea.Cmd, bool) {
	if d.focus.at == listenBrainzCancelControl {
		return nil, true
	}

	return d.link(), false
}

// release wipes the token, as the dialog closes.
func (d *listenBrainzDialog) release() {
	d.token.wipe()
}
