// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// googlePrompt shows where to enter the Google code, the code, and how long it lasts.
const googlePrompt = "Go to %s and enter:\n\n  %s\n\nWaiting for approval · expires in %s\n"

// addGoogle signs in to a Google account through the device flow and adds it, with the browser
// cookies it also reads, if any. The code shows as Google gives it, with how long it lasts, and
// the wait ends when the user approves or refuses, or the code expires.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the code and the result are reported.
//   - sess: the session.
//   - name: the source's name.
//   - version: yt-dlp's version.
//   - login: the timing.
//   - cookies: the browser and profile the source also reads cookies from, or nil for none.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: errNotApproved, a sign-in failure, or the database or secrets failure.
func addGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, name, version string, login *youTubeLogin,
	cookies *browsers.Cookies, opts *options,
) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	in, err := clientInputs(ctx, youtube.CookiesInputs(cookies), opts)
	if err != nil {
		return err
	}

	flow, err := youtubeKind(opts, login.Poll).Begin(ctx, youtube.MethodGoogle, in, nil, nil, opts.HTTP)
	if err != nil {
		return fmt.Errorf("sign in to Google: %w", err)
	}

	defer func() { _ = flow.Close() }()

	found, err := approveGoogle(ctx, out, flow, login)
	if err != nil {
		return err
	}

	added, err := accounts.Record(ctx, sess.Store, store, accounts.KindYouTube, name, &found)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	account, err := youtube.LoginOf(&added)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return output.Line(out, "Added %s (%s), which plays YouTube through yt-dlp %s. It shows in gofi from its "+
		"next start.\n", name, account.Summary(), version)
}

// clientInputs asks for the client ID and the client secret on the terminal and adds them to in.
//
// Parameters:
//   - ctx: bounds the questions.
//   - in: the inputs, which take the client.
//   - opts: the prompt.
//
// Returns:
//   - *signin.Inputs: in, with the client.
//   - error: the prompt's failure.
func clientInputs(ctx context.Context, in *signin.Inputs, opts *options) (*signin.Inputs, error) {
	id, secret, err := askClient(ctx, opts)
	if err != nil {
		return nil, err
	}

	in.Secrets[youtube.FieldClientID], in.Secrets[youtube.FieldClientSecret] = id, secret

	return in, nil
}

// beginGoogleAgain starts signing a YouTube source in to a Google account again, with the OAuth
// client the source keeps, or with one asked for on the terminal for a source in another mode or
// a client the store does not hold, and takes the sign-in's first step.
//
// Parameters:
//   - ctx: bounds the reads, the questions and the call.
//   - kind: the YouTube kind.
//   - in: the browser and profile the source is to read cookies from.
//   - creds: the secrets store.
//   - acct: the account.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - signin.Flow: the sign-in, which the caller closes.
//   - signin.Prompt: its first step.
//   - error: the read, prompt or sign-in failure.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func beginGoogleAgain(
	ctx context.Context, kind youtube.Kind, in *signin.Inputs, creds secrets.Store, acct *accounts.Account,
	opts *options,
) (signin.Flow, signin.Prompt, error) {
	login, err := youtube.LoginOf(acct)
	if err == nil && login.Google {
		flow, prompt, startErr := startGoogleFlow(ctx, kind, in, creds, acct, opts)

		switch {
		case startErr == nil:
			return flow, prompt, nil
		case !errors.Is(startErr, secrets.ErrNotFound):
			return nil, signin.Prompt{}, startErr
		default:
		}
	}

	in, err = clientInputs(ctx, in, opts)
	if err != nil {
		return nil, signin.Prompt{}, err
	}

	return startGoogleFlow(ctx, kind, in, creds, acct, opts)
}

// startGoogleFlow starts a Google sign-in for a source and takes its first step, which gives the
// code.
//
// Parameters:
//   - ctx: bounds the start.
//   - kind: the YouTube kind.
//   - in: the browser and profile, and the client or none to use the one the source keeps.
//   - creds: the secrets store.
//   - acct: the account.
//   - opts: the HTTP client.
//
// Returns:
//   - signin.Flow: the sign-in, which the caller closes, or nil on a failure.
//   - signin.Prompt: its first step.
//   - error: the start's failure, such as a client the store does not hold.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func startGoogleFlow(
	ctx context.Context, kind youtube.Kind, in *signin.Inputs, creds secrets.Store, acct *accounts.Account,
	opts *options,
) (signin.Flow, signin.Prompt, error) {
	flow, err := kind.Begin(ctx, youtube.MethodGoogle, in, acct, creds, opts.HTTP)
	if err != nil {
		return nil, signin.Prompt{}, fmt.Errorf("sign in to Google: %w", err)
	}

	step, err := flow.Next(ctx)

	prompt, ok := step.(signin.Prompt)
	if err == nil && !ok {
		err = signin.ErrNeedsUser
	}

	if err != nil {
		_ = flow.Close()

		return nil, signin.Prompt{}, fmt.Errorf("sign in to Google: %w", err)
	}

	return flow, prompt, nil
}

// approveGoogle starts a Google sign-in, shows its code and waits for the user to approve it.
//
// Parameters:
//   - ctx: bounds the start and the wait.
//   - out: where the code is shown.
//   - flow: the sign-in.
//   - login: the timing.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved, the write failure, or the sign-in failure.
func approveGoogle(ctx context.Context, out io.Writer, flow signin.Flow, login *youTubeLogin) (signin.Result, error) {
	step, err := flow.Next(ctx)
	if err != nil {
		return signin.Result{}, fmt.Errorf("sign in to Google: %w", err)
	}

	prompt, ok := step.(signin.Prompt)
	if !ok {
		return signin.Result{}, signin.ErrNeedsUser
	}

	return waitGoogle(ctx, out, flow, &prompt, login)
}

// waitGoogle shows the code of a Google sign-in and waits for the user to approve it.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the code is shown.
//   - flow: the sign-in, past its first step.
//   - prompt: the first step.
//   - login: the timing.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved when the code expired or the wait ran out, the write failure, or the
//     sign-in failure.
func waitGoogle(
	ctx context.Context, out io.Writer, flow signin.Flow, prompt *signin.Prompt, login *youTubeLogin,
) (signin.Result, error) {
	err := output.Line(out, googlePrompt, prompt.URL, prompt.Code, format.Countdown(prompt.Expires))
	if err != nil {
		return signin.Result{}, err
	}

	waitCtx, cancel := ctx, context.CancelFunc(func() {})
	if login.Wait > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, login.Wait)
	}

	defer cancel()

	found, err := signin.Finish(waitCtx, flow)

	switch {
	case err == nil:
		return found, nil
	case errors.Is(err, google.ErrCodeExpired), ctx.Err() == nil && waitCtx.Err() != nil:
		return signin.Result{}, errNotApproved
	default:
		return signin.Result{}, fmt.Errorf("sign in to Google: %w", err)
	}
}
