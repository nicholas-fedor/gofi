// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
)

// SoundCloudLogin is how source add soundcloud and source edit --sign-in sign in.
type SoundCloudLogin struct {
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

// ErrTestWhileRunning is returned by source test for a SoundCloud source while gofi runs: the
// test renews the sign-in, which spends the refresh token the running gofi holds.
var ErrTestWhileRunning = errors.New("already running: a SoundCloud test renews its sign-in, so quit gofi first")

// AddSoundCloud adds a SoundCloud source with the user's own app: it asks for the app's client ID
// and client secret on the terminal, prints the redirect address to register and the sign-in
// link, and finishes the sign-in when the browser reaches gofi's loopback listener, or with the
// address the browser ended on, pasted on the terminal.
//
// Parameters:
//   - ctx: bounds the questions, the sign-in and the writes.
//   - out: where the link and the result are reported.
//   - sess: the session, which holds the instance lock.
//   - name: the source's name, or "" for SoundCloud.
//   - login: where the sign-in listens and how long it waits.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName] or [accounts.ErrExists] before
//     anything is asked, a sign-in failure, or the database or secrets failure.
func AddSoundCloud(
	ctx context.Context, out io.Writer, sess *session.Session, name string, login *SoundCloudLogin, opts *Options,
) error {
	if name == "" {
		name = soundcloud.Name
	}

	err := checkNewName(ctx, sess, name)
	if err != nil {
		return err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	id, secret, err := askClient(ctx, opts)
	if err != nil {
		return err
	}

	link, err := soundcloud.StartAt(ctx, opts.HTTP, id, secret, listenOf(login))
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	defer func() { _ = link.Close() }()

	err = approveSoundCloud(ctx, out, link, login, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	added, err := link.Add(ctx, sess.Store, store, name)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (SoundCloud · %s). It shows in gofi from its next start.\n", name, added.User)
}

// testSoundCloud checks a SoundCloud source: it renews the sign-in, which spends the stored
// refresh token and stores the new one, so the caller holds the instance lock, and reads the
// account's username and how many playlists it lists.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - acct: the account.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: the sign-in's failure, which names the command that signs in again.
func testSoundCloud(ctx context.Context, out io.Writer, acct *accounts.Account, opts *Options) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	src, err := soundcloud.Connect(ctx, store, acct, opts.HTTP)
	if err == nil {
		var summary soundcloud.Summary

		summary, err = src.Summary(ctx)
		if err == nil {
			return write(out, "%s works (%s).\n", acct.Name, summary)
		}
	}

	if errors.Is(err, sources.ErrSignIn) {
		return fmt.Errorf("test %s: %w (sign in again with gofi source edit %s --sign-in)", acct.Name, err,
			acct.Name)
	}

	return fmt.Errorf("test %s: %w", acct.Name, err)
}

// signInSoundCloud signs a SoundCloud source in again with the app it keeps, or with one asked
// for on the terminal when the store does not hold it, and stores the new sign-in in place.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the link is reported.
//   - sess: the session.
//   - acct: the source.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: what the source signs in as, for the result.
//   - error: the sign-in, database or secrets failure.
func signInSoundCloud(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, opts *Options,
) (string, error) {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	link, err := soundcloud.StartAgain(ctx, opts.HTTP, store, acct)
	if err != nil {
		id, secret, askErr := askClient(ctx, opts)
		if askErr != nil {
			return "", askErr
		}

		link, err = soundcloud.Start(ctx, opts.HTTP, id, secret)
		if err != nil {
			return "", fmt.Errorf("sign in to SoundCloud: %w", err)
		}
	}

	defer func() { _ = link.Close() }()

	err = approveSoundCloud(ctx, out, link, &SoundCloudLogin{Listen: "", Wait: 0}, opts)
	if err != nil {
		return "", err
	}

	stored, err := link.Relink(ctx, sess.Store, store, acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The soundcloud package says what failed.
	}

	return "SoundCloud · " + stored.User, nil
}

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
//   - error: [ErrNotApproved] when the input ends or the wait runs out before approval, or the
//     write failure.
func approveSoundCloud(
	ctx context.Context, out io.Writer, link *soundcloud.Link, login *SoundCloudLogin, opts *Options,
) error {
	err := write(out, soundCloudPrompt, link.Redirect(), link.URL())
	if err != nil {
		return err
	}

	listenErr := link.Listening()
	if listenErr != nil {
		err = write(out, soundCloudPasteOnly, listenErr)
	} else {
		err = write(out, soundCloudListening)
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
//   - error: [ErrNotApproved] when the input ends or the wait fails before approval, or the
//     write failure.
func readAddresses(
	ctx context.Context, out io.Writer, link *soundcloud.Link, waited <-chan error, opts *Options,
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
			return false, write(out, "Still waiting for the browser.\n")
		}
	}

	err := link.Paste(ctx, pasted)
	if err == nil {
		return true, nil
	}

	return false, write(out, "That address does not finish the sign-in: %v\n", err)
}

// listened returns the outcome of the listener's wait as the sign-in's.
//
// Parameters:
//   - err: the wait's failure, or nil once approved.
//
// Returns:
//   - error: [ErrNotApproved] wrapping err, or nil.
func listened(err error) error {
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotApproved, err)
	}

	return nil
}

// askClient asks for the app's client ID and client secret on the terminal.
//
// Parameters:
//   - ctx: bounds the questions.
//   - opts: the prompt.
//
// Returns:
//   - id: the client ID.
//   - secret: the client secret.
//   - err: the prompt's failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func askClient(ctx context.Context, opts *Options) (id, secret secrets.Secret, err error) {
	id, err = opts.Ask("Client ID: ")(ctx)
	if err != nil {
		return secrets.Secret{}, secrets.Secret{}, fmt.Errorf("ask for the client ID: %w", err)
	}

	secret, err = opts.Ask("Client secret: ")(ctx)
	if err != nil {
		return secrets.Secret{}, secrets.Secret{}, fmt.Errorf("ask for the client secret: %w", err)
	}

	return id, secret, nil
}

// checkNewName refuses a name no new source may take before anything is asked.
//
// Parameters:
//   - ctx: bounds the query.
//   - sess: the session.
//   - name: the name.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists], or the
//     query failure.
func checkNewName(ctx context.Context, sess *session.Session, name string) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	_, err = accounts.Find(ctx, sess.Store, name)

	switch {
	case err == nil:
		return fmt.Errorf("%w: %s", accounts.ErrExists, name)
	case errors.Is(err, accounts.ErrNoAccount):
		return nil
	default:
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}
}

// listenOf returns the loopback address a sign-in listens on.
//
// Parameters:
//   - login: the login, or nil.
//
// Returns:
//   - string: login's address, or [soundcloud.ListenAddress].
func listenOf(login *SoundCloudLogin) string {
	if login == nil || login.Listen == "" {
		return soundcloud.ListenAddress
	}

	return login.Listen
}
