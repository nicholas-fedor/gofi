// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
)

// What the Google sign-in of source add youtube says.
const (
	// googlePrompt shows where to enter the Google code, the code, and how long it lasts.
	googlePrompt = "Go to %s and enter:\n\n  %s\n\nWaiting for approval · expires in %s\n"
	// secondsPerMinute splits the code's life into minutes and seconds.
	secondsPerMinute = 60
)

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
//   - error: [ErrNotApproved], a sign-in failure, or the database or secrets failure.
func addGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, name, version string, login *YouTubeLogin,
	cookies *browsers.Cookies, opts *Options,
) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	link, err := startGoogle(ctx, opts)
	if err != nil {
		return err
	}

	err = approveGoogle(ctx, out, link, login)
	if err != nil {
		return err
	}

	added, err := link.Add(ctx, sess.Store, store, name, cookies)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	account, err := youtube.LoginOf(&added)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (%s), which plays YouTube through yt-dlp %s. It shows in gofi from its next start.\n",
		name, account.Summary(), version)
}

// startGoogle asks for the client ID and the client secret on the terminal and starts a
// sign-in with them.
//
// Parameters:
//   - ctx: bounds the questions and the call.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: the prompt or sign-in failure.
func startGoogle(ctx context.Context, opts *Options) (*youtube.GoogleLink, error) {
	id, err := opts.Ask("Client ID: ")(ctx)
	if err != nil {
		return nil, fmt.Errorf("ask for the client ID: %w", err)
	}

	secret, err := opts.Ask("Client secret: ")(ctx)
	if err != nil {
		return nil, fmt.Errorf("ask for the client secret: %w", err)
	}

	link, err := youtube.StartGoogle(ctx, opts.HTTP, id, secret)
	if err != nil {
		return nil, fmt.Errorf("sign in to Google: %w", err)
	}

	return link, nil
}

// startGoogleAgain starts a sign-in with the OAuth client a Google account keeps, or with one
// asked for on the terminal for an account in another mode or a client the store does not hold.
//
// Parameters:
//   - ctx: bounds the reads, the questions and the call.
//   - creds: the secrets store.
//   - acct: the account.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - *youtube.GoogleLink: the sign-in.
//   - error: the read, prompt or sign-in failure.
func startGoogleAgain(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, opts *Options,
) (*youtube.GoogleLink, error) {
	login, err := youtube.LoginOf(acct)
	if err != nil || !login.Google {
		return startGoogle(ctx, opts)
	}

	link, err := youtube.StartGoogleAgain(ctx, opts.HTTP, creds, acct)

	switch {
	case err == nil:
		return link, nil
	case errors.Is(err, secrets.ErrNotFound):
		return startGoogle(ctx, opts)
	default:
		return nil, fmt.Errorf("sign in to Google: %w", err)
	}
}

// approveGoogle shows the code of a Google sign-in and waits for the user to approve it.
//
// Parameters:
//   - ctx: bounds the wait.
//   - out: where the code is shown.
//   - link: the sign-in.
//   - login: the timing.
//
// Returns:
//   - error: [ErrNotApproved], the write failure, or the sign-in failure.
func approveGoogle(ctx context.Context, out io.Writer, link *youtube.GoogleLink, login *YouTubeLogin) error {
	err := write(out, googlePrompt, link.Page(), link.Code(), countdown(time.Until(link.Expires())))
	if err != nil {
		return err
	}

	return waitGoogle(ctx, link, login)
}

// waitGoogle waits for the user to approve the Google sign-in.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//   - login: the timing.
//
// Returns:
//   - error: [ErrNotApproved] when the code expired or the wait ran out, or the sign-in failure.
func waitGoogle(ctx context.Context, link *youtube.GoogleLink, login *YouTubeLogin) error {
	waitCtx, cancel := ctx, context.CancelFunc(func() {})
	if login.Wait > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, login.Wait)
	}

	defer cancel()

	err := link.Wait(waitCtx, login.Poll)

	switch {
	case err == nil:
		return nil
	case errors.Is(err, google.ErrCodeExpired), ctx.Err() == nil && waitCtx.Err() != nil:
		return ErrNotApproved
	default:
		return fmt.Errorf("sign in to Google: %w", err)
	}
}

// countdown writes how long a code lasts, as minutes and seconds.
//
// Parameters:
//   - left: how long it lasts.
//
// Returns:
//   - string: such as 30:00 or 4:05.
func countdown(left time.Duration) string {
	seconds := max(int(left.Round(time.Second)/time.Second), 0)

	return fmt.Sprintf("%d:%02d", seconds/secondsPerMinute, seconds%secondsPerMinute)
}
