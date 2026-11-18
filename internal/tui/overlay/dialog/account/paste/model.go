// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// State is the wait of a method whose sign-in waits for the browser to come back: the page the
// browser opens, and the field the address it ended on is pasted in.
//
// A State holds no lock, so only the update loop may use it.
type State struct {
	// prompt is the sign-in's first step, which names the page and trades a pasted address.
	prompt signin.Prompt
	// address holds the pasted address, masked, since it carries the sign-in's code.
	address form.Input
	// gen numbers the pastes, so the outcome of one the dialog stopped waiting for is dropped.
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

// New returns the wait for the browser, hidden, with its field empty.
//
// Returns:
//   - State: the wait.
func New() State {
	return State{prompt: signin.Prompt{}, address: form.NewMaskedInput(), gen: 0, busy: false, shown: false}
}

// Address returns the field the browser's address is pasted in.
//
// Returns:
//   - *form.Input: the field.
func (s *State) Address() *form.Input {
	return &s.address
}

// Gen returns the number of the paste the wait waits for.
//
// Returns:
//   - uint64: the number.
func (s *State) Gen() uint64 {
	return s.gen
}

// Hide stops the wait for the browser and hides it, dropping a paste in flight and wiping the
// field.
func (s *State) Hide() {
	s.gen, s.busy, s.shown = s.gen+1, false, false
	s.address.Wipe()
}

// Prompt returns the sign-in's first step, which names the page the browser opens.
//
// Returns:
//   - signin.Prompt: the step, or the zero Prompt before the sign-in started.
func (s *State) Prompt() signin.Prompt {
	return s.prompt
}

// Resting returns the wait's status line while no call says otherwise.
//
// It reads Connecting… while the sign-in starts, then Waiting for approval. When gofi cannot listen
// for the browser, it says why, which leaves the sign-in to a pasted address.
//
// Parameters:
//   - flow: the sign-in, or nil while it starts.
//
// Returns:
//   - form.Status: the status line.
func (s *State) Resting(flow signin.Flow) form.Status {
	switch {
	case flow == nil:
		return form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}
	case s.prompt.Listening != nil:
		return form.Status{
			Text: noListenLeadCopy + redirectHost(s.prompt.Redirect) + noListenTailCopy, Tone: form.ToneWarn,
		}
	default:
		return form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}
	}
}

// Show shows the wait for the browser in place of the form, with the sign-in's first step.
//
// Parameters:
//   - prompt: the first step, or the zero Prompt while the sign-in starts.
func (s *State) Show(prompt *signin.Prompt) {
	s.prompt, s.shown = *prompt, true
}

// Shown reports whether the wait shows in place of the form.
//
// Returns:
//   - bool: whether it shows.
func (s *State) Shown() bool {
	return s.shown
}

// Traded takes in the end of a paste, so another may start.
func (s *State) Traded() {
	s.busy = false
}

// Wipe empties the field, as the dialog closes.
func (s *State) Wipe() {
	s.address.Wipe()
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
