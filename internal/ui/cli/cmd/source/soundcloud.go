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

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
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

// approveSoundCloud shows the redirect address and the sign-in link, then finishes the sign-in
// with whichever comes first: the browser at the loopback listener, which the user confirms with
// enter, or an address pasted on the terminal. A pasted address that does not finish it is
// reported, and another may follow.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the link and the reports go.
//   - link: the sign-in.
//   - login: how long it waits.
//   - opts: the prompt.
//
// Returns:
//   - error: errNotApproved when the input ends or the wait runs out before approval, or the
//     write failure.
func approveSoundCloud(
	ctx context.Context, out io.Writer, link *soundcloud.Link, login *soundCloudLogin, opts *options,
) error {
	err := output.Line(out, soundCloudPrompt, link.Redirect(), link.URL())
	if err != nil {
		return err
	}

	listenErr := link.Listening()
	if listenErr != nil {
		err = output.Line(out, soundCloudPasteOnly, listenErr)
	} else {
		err = output.Line(out, soundCloudListening)
	}

	if err != nil {
		return err
	}

	wait := login.Wait
	if wait <= 0 {
		wait = oauth.WaitTimeout
	}

	waitCtx, cancel := context.WithTimeout(ctx, wait)

	var wg sync.WaitGroup

	waited := make(chan error, 1)

	wg.Go(func() { waited <- link.Wait(waitCtx) })

	defer func() {
		cancel()
		wg.Wait()
	}()

	return readAddresses(ctx, out, link, waited, opts)
}

// readAddresses reads what the user types until the sign-in is approved: a pasted address, or
// enter once the browser reached the listener.
//
// Parameters:
//   - ctx: bounds the questions and the trades.
//   - out: where the reports go.
//   - link: the sign-in.
//   - waited: receives the listener's outcome.
//   - opts: the prompt.
//
// Returns:
//   - error: errNotApproved when the input ends or the wait fails before approval, or the write
//     failure.
func readAddresses(
	ctx context.Context, out io.Writer, link *soundcloud.Link, waited <-chan error, opts *options,
) error {
	for {
		answer, err := opts.Ask(addressPrompt)(ctx)
		if err != nil {
			// The input ended, so only the browser can finish the sign-in.
			return listened(<-waited)
		}

		done, err := takeAnswer(ctx, out, link, waited, strings.TrimSpace(answer.Reveal()))
		if done || err != nil {
			return err
		}
	}
}

// takeAnswer takes one answer at the address prompt: enter alone finishes the sign-in once the
// browser reached the listener, and an address is pasted.
//
// Parameters:
//   - ctx: bounds the trade.
//   - out: where the reports go.
//   - link: the sign-in.
//   - waited: receives the listener's outcome.
//   - pasted: the answer, trimmed.
//
// Returns:
//   - bool: whether the sign-in is over, approved or not.
//   - error: as listened returns, or the write failure.
func takeAnswer(
	ctx context.Context, out io.Writer, link *soundcloud.Link, waited <-chan error, pasted string,
) (bool, error) {
	if pasted == "" {
		select {
		case waitErr := <-waited:
			return true, listened(waitErr)
		default:
			return false, output.Line(out, "Still waiting for the browser.\n")
		}
	}

	err := link.Paste(ctx, pasted)
	if err == nil {
		return true, nil
	}

	return false, output.Line(out, "That address does not finish the sign-in: %v\n", err)
}

// listened returns the outcome of the listener's wait as the sign-in's.
//
// Parameters:
//   - err: the wait's failure, or nil once approved.
//
// Returns:
//   - error: errNotApproved wrapping err, or nil.
func listened(err error) error {
	if err != nil {
		return fmt.Errorf("%w: %w", errNotApproved, err)
	}

	return nil
}
