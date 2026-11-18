// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package code

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Wait is a sign-in that waits for the user to approve it: the sign-in, the code it shows, how
// long the code stays valid, and the wait for its approval, which runs under a context of its own.
//
// A Wait holds no lock, so only the update loop may use it.
type Wait struct {
	// parent is the context the waits derive from.
	parent context.Context //nolint:containedctx // The waits derive from the dialog's lifetime.
	// expires is when the code stops being valid, or zero when the service did not say.
	expires time.Time
	// flow is the sign-in, or nil.
	flow signin.Flow
	// cancel stops the wait for approval, or is nil while none runs.
	cancel context.CancelFunc
	// now reads the clock the code's countdown counts with.
	now func() time.Time
	// code is the code the sign-in waits on, or "".
	code string
}

// New returns a wait with no sign-in.
//
// Parameters:
//   - parent: the context the waits derive from.
//   - now: reads the clock the countdown counts with. Only a code the service says expires reads
//     it.
//
// Returns:
//   - Wait: the wait.
func New(parent context.Context, now func() time.Time) Wait {
	return Wait{parent: parent, expires: time.Time{}, flow: nil, cancel: nil, now: now, code: ""}
}

// Await starts the wait for the approval of the sign-in the wait holds, which lasts until the
// dialog cancels it.
//
// Returns:
//   - [context.Context]: the wait's context.
func (w *Wait) Await() context.Context {
	ctx, cancel := context.WithCancel(w.parent)

	w.cancel = cancel

	return ctx
}

// Cancel stops the wait for approval, and keeps the sign-in and its code.
func (w *Wait) Cancel() {
	if w.cancel != nil {
		w.cancel()

		w.cancel = nil
	}
}

// Code returns the code the sign-in waits on.
//
// Returns:
//   - string: the code, or "".
func (w *Wait) Code() string {
	return w.code
}

// Expired reports whether the code expired, which only a code the service says expires does.
//
// Returns:
//   - bool: whether it expired.
func (w *Wait) Expired() bool {
	return !w.expires.IsZero() && !w.now().Before(w.expires)
}

// Flow returns the sign-in the wait holds.
//
// Returns:
//   - signin.Flow: the sign-in, or nil.
func (w *Wait) Flow() signin.Flow { //nolint:ireturn // The accounts manager hands out the flow of a sign-in.
	return w.flow
}

// Hold holds a sign-in that waits for no code, such as one that waits for the browser.
//
// Parameters:
//   - flow: the sign-in, past its first step.
func (w *Wait) Hold(flow signin.Flow) {
	w.flow = flow
}

// Left returns how long the code stays valid, by the wait's clock.
//
// Returns:
//   - [time.Duration]: the time left, or zero or less for a code that expired or names no expiry.
func (w *Wait) Left() time.Duration {
	if w.expires.IsZero() {
		return 0
	}

	return w.expires.Sub(w.now())
}

// Start shows a sign-in's code and starts the wait for its approval.
//
// The wait lasts as long as the code stays valid, or five minutes when the service names no expiry,
// and a wait that runs out fails as an expired code.
//
// Parameters:
//   - flow: the sign-in, past its code.
//   - prompt: the prompt that shows the code to approve.
//
// Returns:
//   - [context.Context]: the wait's context.
func (w *Wait) Start(flow signin.Flow, prompt *signin.Prompt) context.Context {
	ctx, cancel := context.WithTimeout(w.parent, signin.ApprovalWait(prompt))

	w.flow, w.code, w.cancel = flow, prompt.Code, cancel
	if prompt.Expires > 0 {
		w.expires = w.now().Add(prompt.Expires)
	}

	return ctx
}

// Status returns the status line as it shows.
//
// While a code that expires waits for approval, it is the waiting line with how long the code stays
// valid, which the wait's clock counts down.
//
// Parameters:
//   - line: the dialog's status line.
//   - waiting: the line while the code waits for approval.
//
// Returns:
//   - form.Status: the status line, such as "Waiting for approval · expires in 14:32".
func (w *Wait) Status(line form.Status, waiting string) form.Status {
	if w.cancel == nil || w.expires.IsZero() {
		return line
	}

	return form.Status{
		Text: waiting + style.Separator + signindialog.ExpiresCopy + format.Countdown(w.Left()), Tone: form.ToneBusy,
	}
}

// Stop stops the wait for approval and drops the code.
//
// The wait closes the sign-in as it ends.
func (w *Wait) Stop() {
	w.Cancel()

	w.flow, w.code, w.expires = nil, "", time.Time{}
}

// Take returns the sign-in and lets go of it, as a call that finishes it and closes it takes it.
//
// Returns:
//   - signin.Flow: the sign-in, or nil.
func (w *Wait) Take() signin.Flow { //nolint:ireturn // The accounts manager hands out the flow of a sign-in.
	flow := w.flow

	w.flow = nil

	return flow
}

// Waiting reports whether the wait for approval runs.
//
// Returns:
//   - bool: whether it runs.
func (w *Wait) Waiting() bool {
	return w.cancel != nil
}
