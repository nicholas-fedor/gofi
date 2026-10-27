// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// youTubeName is the name source add youtube gives the source when the user names none: its kind
// as the copy writes it, as the TUI names a server by its kind, such as Navidrome.
const youTubeName = "YouTube"

// ErrAddYouTubeWhileRunning is returned by source add youtube while gofi runs, whose Sources view
// adds YouTube.
var ErrAddYouTubeWhileRunning = errors.New("already running: add YouTube from its Sources view, or quit it first")

// addYouTube turns YouTube on: it checks that yt-dlp runs, then records a YouTube source, which
// gofi registers from its next start. A source with no account or with browser cookies alone
// keeps no credentials, so the secrets store is never opened. With a Google account, the client
// ID and the client secret are asked for on the terminal, never taken from a flag or the
// environment, and the user approves gofi at Google's device page before anything is stored.
// Browser cookies and a Google account go together, each where it serves.
//
// Parameters:
//   - ctx: bounds the check, the sign-in and the writes.
//   - out: where the code and the result are reported.
//   - sess: the session, which holds the instance lock.
//   - name: the source's name, or "" for youTubeName.
//   - login: how the source reaches the account.
//   - opts: finds yt-dlp, and opens the secrets store, asks and signs in for a Google account.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists],
//     [browsers.ErrUnknown] or [browsers.ErrBadProfile] before anything is asked,
//     [ytdlp.ErrNoYtdlp], errNotApproved, a sign-in failure such as [google.ErrInvalidClient], or
//     the database or secrets failure.
func addYouTube(
	ctx context.Context, out io.Writer, sess *session.Session, name string, login *youTubeLogin, opts *options,
) error {
	if name == "" {
		name = youTubeName
	}

	cookies, err := checkYouTube(ctx, sess, name, login)
	if err != nil {
		return err
	}

	version, err := ytdlpVersion(ctx, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	if login.Google {
		return addGoogle(ctx, out, sess, name, version, login, cookies, opts)
	}

	method := youtube.MethodNone
	if cookies != nil {
		method = youtube.MethodCookies
	}

	flow, err := youtubeKind(opts, login.Poll).Begin(ctx, method, youtube.CookiesInputs(cookies), nil, nil, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	found, err := signin.Finish(ctx, flow)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	_, err = accounts.Record(ctx, sess.Store, nil, accounts.KindYouTube, name, &found)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if cookies != nil {
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s with cookies from %s. It shows "+
			"in gofi from its next start.\n", name, version, browsers.Title(cookies.Browser))
	}

	return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s. It shows in gofi from its next "+
		"start.\n", name, version)
}

// checkYouTube refuses what source add youtube cannot add before it asks for anything.
//
// Parameters:
//   - ctx: bounds the query.
//   - sess: the session.
//   - name: the source's name.
//   - login: how the source reaches the account.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil when the login names none.
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists],
//     [browsers.ErrUnknown] or [browsers.ErrBadProfile].
func checkYouTube(
	ctx context.Context, sess *session.Session, name string, login *youTubeLogin,
) (*browsers.Cookies, error) {
	err := checkNewName(ctx, sess, name)
	if err != nil {
		return nil, err
	}

	if login.Cookies == "" {
		return nil, nil //nolint:nilnil // A login without cookies is no failure.
	}

	cookies, err := browsers.ParseCookies(login.Cookies)
	if err != nil {
		return nil, fmt.Errorf("add %s: %w", name, err)
	}

	return &cookies, nil
}
