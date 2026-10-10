// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
)

// What the Google sign-in of source add youtube says.
const (
	// googlePrompt shows where to enter the Google code, the code, and how long it lasts.
	googlePrompt = "Go to %s and enter:\n\n  %s\n\nWaiting for approval · expires in %s\n"
	// secondsPerMinute splits the code's life into minutes and seconds.
	secondsPerMinute = 60
)

// addGoogle signs in to a Google account through the device flow and adds it. The code shows as
// Google gives it, with how long it lasts, and the wait ends when the user approves or refuses,
// or the code expires.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the code and the result are reported.
//   - sess: the session.
//   - name: the source's name.
//   - version: yt-dlp's version.
//   - login: the timing.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [ErrNotApproved], a sign-in failure, or the database or secrets failure.
func addGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, name, version string, login *YouTubeLogin,
	opts *Options,
) error {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	id, err := opts.Ask("Client ID: ")(ctx)
	if err != nil {
		return fmt.Errorf("ask for the client ID: %w", err)
	}

	secret, err := opts.Ask("Client secret: ")(ctx)
	if err != nil {
		return fmt.Errorf("ask for the client secret: %w", err)
	}

	link, err := youtube.StartGoogle(ctx, opts.HTTP, id, secret)
	if err != nil {
		return fmt.Errorf("sign in to Google: %w", err)
	}

	err = write(out, googlePrompt, link.Page(), link.Code(), countdown(time.Until(link.Expires())))
	if err != nil {
		return err
	}

	err = waitGoogle(ctx, link, login)
	if err != nil {
		return err
	}

	added, err := link.Add(ctx, sess.Store, store, name)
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
