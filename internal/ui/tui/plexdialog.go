// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// plexPhase is where the Link Plex dialog's sign-in stands.
type plexPhase int

// plexDialog is the Link Plex dialog: the code the user enters at plex.tv/link and how long it
// stays valid, while the sign-in waits for approval, then the account's servers to choose from
// when it owns several. It links a Plex source already added the same way. The wait stops when
// the dialog closes, and the account token stays inside the link until a server is added.
//
// A plexDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type plexDialog struct {
	// expires is when the code stops being valid, by now, or zero when plex.tv did not say.
	expires time.Time
	// parent is the context the wait for approval derives from.
	parent context.Context //nolint:containedctx // The wait stops on its own when the dialog closes.
	// linker signs in through plex.tv and adds the server.
	linker PlexLinker
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// now reads the clock the countdown counts with.
	now func() time.Time
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// link is the sign-in, or nil before plex.tv gave a code.
	link *plex.Link
	// relink is the key of the source the dialog links again, or "" for a new server.
	relink string
	// status is the status line, when the phase does not make its own.
	status form.Status
	// choices are the servers to choose from.
	choices []plex.Resource
	// focus is the control in focus.
	focus form.Focus
	// choice is the server chosen among choices.
	choice int
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// phase is where the sign-in stands.
	phase plexPhase
}

// plexStartedMsg delivers the outcome of starting a plex.tv sign-in.
type plexStartedMsg struct {
	// err is the failure, or nil.
	err error
	// link is the sign-in.
	link *plex.Link
	// owner is the dialog that asked.
	owner *plexDialog
	// gen is the call's number.
	gen uint64
}

// plexApprovedMsg delivers the servers to choose from once the user approved the code.
type plexApprovedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *plexDialog
	// choices are the servers to choose from.
	choices []plex.Resource
	// gen is the call's number.
	gen uint64
}

// plexTickMsg moves the countdown of the code on by a second.
type plexTickMsg struct {
	// owner is the dialog whose countdown it is.
	owner *plexDialog
	// gen is the wait's number.
	gen uint64
}

// Phases of the Link Plex dialog.
const (
	// plexStarting waits for plex.tv to give a code.
	plexStarting plexPhase = iota + 1
	// plexWaiting shows the code while the user approves it.
	plexWaiting
	// plexChoosing lists the account's servers to choose from.
	plexChoosing
	// plexAdding adds the chosen server.
	plexAdding
	// plexFailed shows why the sign-in stopped.
	plexFailed
)

// Controls of the Link Plex dialog while it shows the code, in focus order. While it lists the
// servers, each server takes focus first, then Cancel and Add source.
const (
	// plexCopyControl is the Copy link button.
	plexCopyControl = 0
	// plexCancelControl is the Cancel button.
	plexCancelControl = 1
	// plexCodeControls is how many controls take focus while the code shows.
	plexCodeControls = 2
	// plexChoiceButtons is how many buttons follow the servers: Cancel and Add source.
	plexChoiceButtons = 2
)

// Copy of the Link Plex dialog, from its board and in its voice.
const (
	// plexTitle is the dialog's title.
	plexTitle = "Link Plex"
	// plexOpenCopy starts the line above the code, before the link page.
	plexOpenCopy = "Open "
	// plexLinkCopy is the link page as the line shows it.
	plexLinkCopy = "plex.tv/link"
	// plexEnterCopy ends the line above the code.
	plexEnterCopy = " and enter:"
	// plexWaitingCopy is the status line while the code waits for approval.
	plexWaitingCopy = "Waiting for approval"
	// plexExpiresCopy comes before the countdown of the code.
	plexExpiresCopy = "expires in "
	// copyLinkCopy copies the link page to the clipboard.
	copyLinkCopy = "Copy link"
	// chooseServerCopy heads the account's servers.
	chooseServerCopy = "Choose a server:"
	// codeExpiredCopy is the status line once the code expired.
	codeExpiredCopy = "The code expired"
	// noPlexServerCopy is the status line of an account with no server.
	noPlexServerCopy = "The Plex account has no server"
	// plexTick is how often the countdown moves on.
	plexTick = time.Second
)

// newPlexDialog returns the dialog, which asks plex.tv for a code as it opens.
//
// Parameters:
//   - parent: the context the wait for approval derives from.
//   - linker: signs in through plex.tv and adds the server.
//   - run: turns work into a command that runs outside the update loop.
//   - now: reads the clock the countdown counts with.
//   - relink: the key of the source to link again, or "" for a new server.
//
// Returns:
//   - *plexDialog: the dialog.
func newPlexDialog(
	parent context.Context, linker PlexLinker, run runFunc, now func() time.Time, relink string,
) *plexDialog {
	return &plexDialog{
		parent: parent, linker: linker, run: run, now: now, expires: time.Time{}, cancel: nil, link: nil,
		status: form.Status{Text: connectingCopy, Tone: form.ToneBusy}, choices: nil, relink: relink,
		focus: form.Focus{At: plexCopyControl, Count: plexCodeControls}, choice: 0, gen: 0, phase: plexStarting,
	}
}

// Key handles a key press: the focus keys, enter on the control in focus, and esc to close.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, unused since the dialog has no field.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *plexDialog) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		if d.phase == plexChoosing && d.focus.At < len(d.choices) {
			d.choice = d.focus.At
		}

		return nil, false
	default:
		return nil, false
	}
}

// Land takes in the outcome of the dialog's calls: the code, which then waits for approval,
// the servers to choose from, the countdown's ticks, and the server added or linked. An outcome
// the dialog no longer waits for is dropped, and so is a wait it stopped itself.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the dialog closed, because the server was added or linked.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *plexDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case plexStartedMsg:
		return d.started(&msg), false, true
	case plexApprovedMsg:
		return d.approved(&msg), false, true
	case plexTickMsg:
		return d.tick(), false, true
	case serverAddedMsg:
		if msg.err == nil {
			return nil, true, true
		}

		d.fail(msg.err)

		return nil, false, true
	default:
		// No other outcome names the dialog.
		return nil, false, false
	}
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *plexDialog) Paste(string) tea.Cmd { return nil }

// Release stops the wait for approval and drops the account token, as the dialog closes.
func (d *plexDialog) Release() {
	d.stopWait()

	if d.link != nil {
		d.link.Forget()
	}
}

// fail shows why the sign-in stopped, unless the dialog stopped it itself.
//
// Parameters:
//   - err: the failure.
func (d *plexDialog) fail(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	d.stopWait()

	d.phase, d.status = plexFailed, failedStatus(err)
}

// press presses the control in focus: Copy link copies the link page to the clipboard, Cancel
// closes the dialog, and while the servers show, a server or Add source adds the server chosen.
//
// Returns:
//   - tea.Cmd: the copy or the add, or nil.
//   - bool: whether the dialog closed.
func (d *plexDialog) press() (tea.Cmd, bool) {
	if d.phase == plexChoosing {
		switch {
		case d.focus.At < len(d.choices):
			d.choice = d.focus.At

			return d.add(&d.choices[d.choice]), false
		case d.focus.At == len(d.choices):
			return nil, true
		default:
			return d.add(&d.choices[d.choice]), false
		}
	}

	switch d.focus.At {
	case plexCopyControl:
		return tea.SetClipboard(plex.LinkPage), false
	case plexCancelControl:
		return nil, true
	default:
		return nil, false
	}
}
