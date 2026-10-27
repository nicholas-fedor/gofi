// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/oauth"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// soundCloudLogin is how source add soundcloud and source edit --sign-in sign in.
type soundCloudLogin struct {
	// Listen is the loopback address the sign-in listens on, or "" for
	// [soundcloud.ListenAddress].
	Listen string
	// Wait is how long the sign-in waits for the browser, or 0 for [oauth.WaitTimeout].
	Wait time.Duration
}

// approval is the outcome of the wait for a SoundCloud sign-in's approval.
type approval struct {
	// err is the wait's failure, or nil.
	err error
	// found is what the sign-in found.
	found signin.Result
}

// What the SoundCloud sign-in says on the terminal.
const (
	// soundCloudPrompt shows the redirect address to register and the sign-in link.
	soundCloudPrompt = "Register this redirect URI in your SoundCloud app:\n\n  %s\n\n" +
		"Open this link to sign in:\n\n  %s\n\n"
	// soundCloudListening says how the sign-in finishes while gofi listens for the browser.
	soundCloudListening = "Press enter once the browser says gofi has the sign-in. If the browser runs on another " +
		"machine, paste the address it ended on, then press enter.\n"
	// soundCloudPasteOnly says how the sign-in finishes when gofi cannot listen.
	soundCloudPasteOnly = "gofi cannot listen for the browser (%v), so paste the address the browser ended on, " +
		"then press enter.\n"
	// addressPrompt asks for the pasted address, which the terminal does not echo.
	addressPrompt = "Address (not shown): "
)

// startSoundCloud takes a SoundCloud sign-in's first step, which listens for the browser and
// hands out the page to open.
//
// Parameters:
//   - ctx: bounds the start.
//   - flow: the sign-in.
//
// Returns:
//   - signin.Prompt: the page, the redirect address, and whether gofi listens for the browser.
//   - error: the start's failure, such as an app the store does not hold.
func startSoundCloud(ctx context.Context, flow signin.Flow) (signin.Prompt, error) {
	step, err := flow.Next(ctx)
	if err != nil {
		return signin.Prompt{}, err //nolint:wrapcheck // The caller names the source.
	}

	prompt, ok := step.(signin.Prompt)
	if !ok || prompt.Paste == nil {
		return signin.Prompt{}, signin.ErrNeedsUser
	}

	return prompt, nil
}

// approveSoundCloud shows the redirect address and the sign-in link, then finishes the sign-in
// with whichever comes first: the browser at the loopback listener, which the user confirms with
// enter, or an address pasted on the terminal. A pasted address that does not finish it is
// reported, and another may follow.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the link and the reports go.
//   - flow: the sign-in, past its first step.
//   - prompt: the first step.
//   - login: how long it waits.
//   - opts: the prompt.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved when the input ends or the wait runs out before approval, or the
//     write failure.
func approveSoundCloud(
	ctx context.Context, out io.Writer, flow signin.Flow, prompt *signin.Prompt, login *soundCloudLogin,
	opts *options,
) (signin.Result, error) {
	err := output.Line(out, soundCloudPrompt, prompt.Redirect, prompt.URL)
	if err != nil {
		return signin.Result{}, err
	}

	if prompt.Listening != nil {
		err = output.Line(out, soundCloudPasteOnly, prompt.Listening)
	} else {
		err = output.Line(out, soundCloudListening)
	}

	if err != nil {
		return signin.Result{}, err
	}

	wait := login.Wait
	if wait <= 0 {
		wait = oauth.WaitTimeout
	}

	waitCtx, cancel := context.WithTimeout(ctx, wait)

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
//   - prompt: the sign-in's first step, which takes the pasted address.
//   - waited: receives the wait's outcome.
//   - opts: the prompt.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved when the input ends or the wait fails before approval, or the write
//     failure.
func readAddresses(
	ctx context.Context, out io.Writer, prompt *signin.Prompt, waited <-chan approval, opts *options,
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

// takeAnswer takes one answer at the address prompt: enter alone finishes the sign-in once the
// browser reached the listener, and an address is pasted, which ends the wait once it approves
// the sign-in.
//
// Parameters:
//   - ctx: bounds the trade.
//   - out: where the reports go.
//   - prompt: the sign-in's first step, which takes the pasted address.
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
//   - error: errNotApproved wrapping the wait's failure, or nil.
func (a approval) outcome() (signin.Result, error) {
	if a.err != nil {
		return signin.Result{}, fmt.Errorf("%w: %w", errNotApproved, a.err)
	}

	return a.found, nil
}
