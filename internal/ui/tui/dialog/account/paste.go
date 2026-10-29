// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"net/url"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// pasteState is the wait of a method whose sign-in waits for the browser to come back: the page
// the browser opens, and the field the address it ended on is pasted in.
type pasteState struct {
	// prompt is the sign-in's first step, which names the page and trades a pasted address.
	prompt signin.Prompt
	// address holds the pasted address, masked, since it carries the sign-in's code.
	address form.Input
	// gen numbers the pastes, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// busy reports whether a paste is in flight.
	busy bool
	// shown reports whether the wait shows in place of the form.
	shown bool
}

// Copy of the wait for the browser, from its boards and in their voice.
const (
	// noListenLeadCopy starts the status line when gofi cannot listen for the browser.
	noListenLeadCopy = "Cannot listen on "
	// noListenTailCopy ends the status line when gofi cannot listen for the browser.
	noListenTailCopy = " · paste the address"
	// pasteMissingCopy is the status line of an empty paste.
	pasteMissingCopy = "Paste the address your browser opened"
)

// StopStrayStart closes the sign-in of a start whose dialog closed before it landed, so no code
// waits on nothing and no listener for the browser outlives its dialog. The dialog that started
// it, while it still shows, takes it in itself.
//
// Parameters:
//   - msg: the message.
//   - open: the dialog that shows, or nil.
//
// Returns:
//   - bool: whether the message was the start of an account dialog.
func StopStrayStart(msg tea.Msg, open dialog.Dialog) bool {
	started, ok := msg.(startedMsg)
	if !ok {
		return false
	}

	if started.flow != nil && (started.owner == nil || open == nil || started.owner != any(open)) {
		_ = started.flow.Close()
	}

	return true
}

// newPasteState returns the wait for the browser, hidden, with its field empty.
//
// Returns:
//   - pasteState: the wait.
func newPasteState() pasteState {
	return pasteState{prompt: signin.Prompt{}, address: form.NewMaskedInput(), gen: 0, busy: false, shown: false}
}

// prompted takes in a started sign-in that waits for the browser: the wait shows with the focus
// in the address field, and the wait for approval runs.
//
// Parameters:
//   - flow: the sign-in, past its first step.
//   - prompt: the first step.
//
// Returns:
//   - tea.Cmd: the wait.
func (d *Dialog) prompted(flow signin.Flow, prompt *signin.Prompt) tea.Cmd {
	d.flow, d.paste.prompt, d.paste.shown = flow, *prompt, true
	d.focus = form.Focus{At: 0, Count: d.controls()}
	d.status = d.pasteResting()

	return d.waitPaste()
}

// waitPaste waits for the sign-in's approval, by the browser or a paste, then finishes it, under
// a context of its own that the dialog cancels when it closes.
//
// Returns:
//   - tea.Cmd: the wait, which delivers a [signindialog.ServerAddedMsg].
func (d *Dialog) waitPaste() tea.Cmd {
	ctx, cancel := context.WithCancel(d.deps.Parent)

	d.cancel = cancel

	return d.finish(ctx, d.flow)
}

// pasteAddress trades the pasted address for the sign-in's approval, unless a paste is in
// flight, the sign-in has not started, or the field is empty.
//
// Returns:
//   - tea.Cmd: the paste, which delivers a pastedMsg, or nil.
func (d *Dialog) pasteAddress() tea.Cmd {
	switch {
	case d.paste.busy, d.flow == nil, d.paste.prompt.Paste == nil:
		return nil
	case d.paste.address.Empty():
		d.status = form.Status{Text: pasteMissingCopy, Tone: form.ToneFailed}

		return nil
	default:
	}

	d.paste.busy, d.paste.gen = true, d.paste.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	paste, address, gen := d.paste.prompt.Paste, d.paste.address.Text(), d.paste.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		return pastedMsg{err: paste(ctx, address), owner: d, gen: gen}
	})
}

// pasted takes in the outcome of a paste. An approved sign-in reads Adding… while the add runs,
// which starts again when the wait had ended. An address the kind words as one to paste again
// says so and keeps the wait, and any other failure stops the sign-in.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the add, or nil.
func (d *Dialog) pasted(msg *pastedMsg) tea.Cmd {
	d.paste.busy = false

	switch {
	case msg.err == nil:
		d.status = form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}
		if d.cancel != nil {
			return nil
		}

		return d.waitPaste()
	case errors.Is(msg.err, context.Canceled):
		return nil
	case d.keeps(msg.err):
		d.status = d.failure(msg.err)

		return nil
	default:
		d.failed(d.failure(msg.err))

		return nil
	}
}

// failed stops the sign-in and says why. A new source that waits for the browser goes back to
// its form, with its fields kept and the focus on its action. A sign-in again that waits for the
// browser keeps its wait and its sign-in, so a paste may still approve it. Any other dialog stops
// the wait for a code and drops it.
//
// Parameters:
//   - line: why the sign-in stopped.
func (d *Dialog) failed(line form.Status) {
	switch {
	case d.paste.shown && d.mode == modeAdd:
		d.closeFlow()
		d.stopWait()

		d.gen, d.paste.gen = d.gen+1, d.paste.gen+1
		d.busy, d.paste.busy, d.paste.shown = false, false, false
		d.paste.address.Wipe()

		d.focus = form.Focus{At: 0, Count: d.controls()}
		d.focus.At = d.Control(ActionControl)
	case d.paste.shown:
		d.cancelWait()
	default:
		d.stopWait()
	}

	d.status = line
}

// failure returns the status line of a failed sign-in, in the kind's own words for the failures
// it tells apart, or as [status.Failed] words it.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) failure(err error) form.Status {
	for _, known := range d.kind.Failures {
		if errors.Is(err, known.Is) {
			return form.Status{Text: known.Text, Tone: form.ToneFailed}
		}
	}

	return status.Failed(err)
}

// keeps reports whether a pasted address that fails with err keeps the wait, as one from another
// sign-in does.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) keeps(err error) bool {
	return slices.ContainsFunc(d.kind.Failures, func(known Failure) bool {
		return known.Keeps && errors.Is(err, known.Is)
	})
}

// pasteResting returns the wait's status line while no call says otherwise: Connecting… while
// the sign-in starts, then Waiting for approval, or why gofi cannot listen for the browser, which
// leaves the sign-in to a pasted address.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) pasteResting() form.Status {
	switch {
	case d.flow == nil:
		return form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}
	case d.paste.prompt.Listening != nil:
		return form.Status{
			Text: noListenLeadCopy + redirectHost(d.paste.prompt.Redirect) + noListenTailCopy, Tone: form.ToneWarn,
		}
	default:
		return form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}
	}
}

// redirectHost returns the host and port of a redirect address, as the wait names it.
//
// Parameters:
//   - redirect: the redirect address.
//
// Returns:
//   - string: such as 127.0.0.1:8765, or the address as it is when it does not parse.
func redirectHost(redirect string) string {
	parsed, err := url.Parse(redirect)
	if err != nil || parsed.Host == "" {
		return redirect
	}

	return parsed.Host
}
