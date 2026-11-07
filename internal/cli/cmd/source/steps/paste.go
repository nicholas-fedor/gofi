// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package steps

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// approval is the outcome of the wait for a sign-in's approval.
type approval struct {
	// err is the wait's failure, or nil.
	err error
	// found is what the sign-in found.
	found signin.Result
}

// What a sign-in that takes a pasted address says on the terminal.
const (
	// pasteListening says how the sign-in finishes while gofi listens for the browser.
	pasteListening = "Press enter once the browser says gofi has the sign-in. If the browser runs on another " +
		"machine, paste the address it ended on, then press enter.\n"
	// pasteOnly says how the sign-in finishes when gofi cannot listen.
	pasteOnly = "gofi cannot listen for the browser (%v), so paste the address the browser ended on, " +
		"then press enter.\n"
	// addressPrompt asks for the pasted address, which the terminal does not echo.
	addressPrompt = "Address (not shown): "
)

// approvePasted shows a prompt that takes a pasted address, as the kind words it. Then it finishes
// the sign-in with whichever comes first: the browser at the loopback listener, which the user
// confirms with enter, or an address pasted on the terminal. A pasted address that does not
// finish it is reported, and another may follow. The wait lasts as long as the options say, or as
// long as the prompt allows.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the link and the reports go.
//   - flow: the sign-in, past the prompt.
//   - prompt: the prompt.
//   - shown: the prompt as the kind words it, such as the redirect address and the sign-in link.
//   - opts: the prompt to read answers with, and the wait.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the failure of a sign-in not approved in time when the input ends or the wait runs out
//     first, or the write failure.
func approvePasted(
	ctx context.Context, out io.Writer, flow signin.Flow, prompt *signin.Prompt, shown string, opts *Options,
) (signin.Result, error) {
	err := output.Line(out, "%s", shown)
	if err != nil {
		return signin.Result{}, err
	}

	if prompt.Listening != nil {
		err = output.Line(out, pasteOnly, prompt.Listening)
	} else {
		err = output.Line(out, pasteListening)
	}

	if err != nil {
		return signin.Result{}, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(opts.Wait, signin.ApprovalWait(prompt)))

	var wg sync.WaitGroup

	waited := make(chan approval, 1)

	wg.Go(func() {
		found, waitErr := signin.Finish(waitCtx, flow)
		waited <- approval{found: found, err: waitErr}
	})

	defer func() {
		cancel()
		wg.Wait()
	}()

	return readAddresses(ctx, out, prompt, waited, opts)
}

// readAddresses reads what the user types until the sign-in is approved: a pasted address, or
// enter once the browser reached the listener.
//
// Parameters:
//   - ctx: bounds the questions and the trades.
//   - out: where the reports go.
//   - prompt: the sign-in's prompt, which takes the pasted address.
//   - waited: receives the wait's outcome.
//   - opts: the prompt.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the failure of a sign-in not approved in time when the input ends or the wait fails
//     first, or the write failure.
func readAddresses(
	ctx context.Context, out io.Writer, prompt *signin.Prompt, waited <-chan approval, opts *Options,
) (signin.Result, error) {
	for {
		answer, err := opts.Ask(addressPrompt)(ctx)
		if err != nil {
			// The input ended, so only the browser can finish the sign-in.
			return (<-waited).outcome()
		}

		done, found, err := takeAnswer(ctx, out, prompt, waited, strings.TrimSpace(answer.Reveal()))
		if done || err != nil {
			return found, err
		}
	}
}

// takeAnswer takes one answer at the address prompt. Enter alone finishes the sign-in once the
// browser reached the listener. Any other answer is a pasted address, which ends the wait once it
// approves the sign-in.
//
// Parameters:
//   - ctx: bounds the trade.
//   - out: where the reports go.
//   - prompt: the sign-in's prompt, which takes the pasted address.
//   - waited: receives the wait's outcome.
//   - pasted: the answer, trimmed.
//
// Returns:
//   - bool: whether the sign-in is over, approved or not.
//   - signin.Result: what the sign-in found, once over.
//   - error: as the wait's outcome returns, or the write failure.
func takeAnswer(
	ctx context.Context, out io.Writer, prompt *signin.Prompt, waited <-chan approval, pasted string,
) (bool, signin.Result, error) {
	if pasted == "" {
		select {
		case done := <-waited:
			found, err := done.outcome()

			return true, found, err
		default:
			return false, signin.Result{}, output.Line(out, "Still waiting for the browser.\n")
		}
	}

	err := prompt.Paste(ctx, pasted)
	if err == nil {
		found, waitErr := (<-waited).outcome()

		return true, found, waitErr
	}

	return false, signin.Result{}, output.Line(out, "That address does not finish the sign-in: %v\n", err)
}

// outcome returns the wait's outcome as the sign-in's.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the failure of a sign-in not approved in time, wrapping the wait's failure, or nil.
func (a approval) outcome() (signin.Result, error) {
	if a.err != nil {
		return signin.Result{}, fmt.Errorf("%w: %w", ErrNotApproved, a.err)
	}

	return a.found, nil
}
