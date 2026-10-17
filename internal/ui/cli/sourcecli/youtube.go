// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// Ytdlp is the yt-dlp a YouTube source runs, as the source commands check it.
type Ytdlp interface {
	// Version asks yt-dlp for its version.
	Version(ctx context.Context) (string, error)
}

// YouTube is a YouTube source, as source test checks it.
type YouTube interface {
	// Describe checks yt-dlp, and with an account, lists the account's playlists.
	Describe(ctx context.Context) (string, error)
}

// YouTubeLogin is how source add youtube reaches the user's account: with no account, through a
// browser's cookies, through a Google account, or through both.
type YouTubeLogin struct {
	// Cookies is the browser, and the profile, whose YouTube session yt-dlp reads, written as
	// BROWSER[:PROFILE], or "".
	Cookies string
	// Poll is how often the Google sign-in checks for approval, or 0 for as often as Google asks.
	Poll time.Duration
	// Wait is how long the Google sign-in waits for approval, or 0 until its code expires.
	Wait time.Duration
	// Google signs in to a Google account through the user's own OAuth client.
	Google bool
}

// What source add youtube says.
const (
	// YouTubeName is the name source add youtube gives the source when the user names none: its
	// kind as the copy writes it, as the TUI names a server by its kind, such as Navidrome.
	YouTubeName = "YouTube"
)

// ErrAddYouTubeWhileRunning is returned by source add youtube while gofi runs, whose Sources view
// adds YouTube.
var ErrAddYouTubeWhileRunning = errors.New("already running: add YouTube from its Sources view, or quit it first")

// FindYtdlp looks for yt-dlp on the PATH, as [ytdlp.FindRunner] does.
//
// Returns:
//   - Ytdlp: the yt-dlp found.
//   - error: [ytdlp.ErrNoYtdlp] when yt-dlp is not on the PATH.
//
//nolint:ireturn,iface // The commands check yt-dlp through the interface, which tests replace.
func FindYtdlp() (Ytdlp, error) {
	runner, err := ytdlp.FindRunner()
	if err != nil {
		return nil, err //nolint:wrapcheck // The error says yt-dlp is not installed.
	}

	return runner, nil
}

// ConnectYouTube returns a function that builds the source of a YouTube account, as
// [youtube.Connect] does, through the yt-dlp on the PATH.
//
// Parameters:
//   - client: the HTTP client a Google account's library is read over.
//
// Returns:
//   - func(context.Context, secrets.Store, *accounts.Account) (YouTube, error): builds the
//     source, failing with [ytdlp.ErrNoYtdlp] when yt-dlp is not installed.
func ConnectYouTube(
	client *http.Client,
) func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error) {
	return func(ctx context.Context, creds secrets.Store, acct *accounts.Account) (YouTube, error) {
		runner, err := ytdlp.FindRunner()
		if err != nil {
			return nil, fmt.Errorf("%w (install yt-dlp, then try again)", err)
		}

		return youtube.Connect(ctx, creds, acct, runner, client)
	}
}

// AddYouTube turns YouTube on: it checks that yt-dlp runs, then records a YouTube source, which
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
//   - name: the source's name, or "" for [YouTubeName].
//   - login: how the source reaches the account.
//   - opts: finds yt-dlp, and opens the secrets store, asks and signs in for a Google account.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists],
//     [browsers.ErrUnknown] or [browsers.ErrBadProfile] before anything is asked,
//     [ytdlp.ErrNoYtdlp], [ErrNotApproved], a sign-in failure such as
//     [google.ErrInvalidClient], or the database or secrets failure.
func AddYouTube(
	ctx context.Context, out io.Writer, sess *session.Session, name string, login *YouTubeLogin, opts *Options,
) error {
	if name == "" {
		name = YouTubeName
	}

	cookies, err := checkYouTube(ctx, sess, name, login)
	if err != nil {
		return err
	}

	version, err := ytdlpVersion(ctx, opts)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	switch {
	case login.Google:
		return addGoogle(ctx, out, sess, name, version, login, cookies, opts)
	case cookies != nil:
		_, err = youtube.AddCookies(ctx, sess.Store, name, *cookies)
		if err != nil {
			return err //nolint:wrapcheck // accounts errors already say what failed.
		}

		return write(out, "Added %s, which plays YouTube through yt-dlp %s with cookies from %s. It shows in "+
			"gofi from its next start.\n", name, version, browsers.Title(cookies.Browser))
	default:
		_, err = youtube.AddAnonymous(ctx, sess.Store, name)
		if err != nil {
			return err //nolint:wrapcheck // accounts errors already say what failed.
		}

		return write(out, "Added %s, which plays YouTube through yt-dlp %s. It shows in gofi from its next start.\n",
			name, version)
	}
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
	ctx context.Context, sess *session.Session, name string, login *YouTubeLogin,
) (*browsers.Cookies, error) {
	err := accounts.CheckName(name)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var cookies *browsers.Cookies

	if login.Cookies != "" {
		parsed, parseErr := browsers.ParseCookies(login.Cookies)
		if parseErr != nil {
			return nil, fmt.Errorf("add %s: %w", name, parseErr)
		}

		cookies = &parsed
	}

	_, err = accounts.Find(ctx, sess.Store, name)

	switch {
	case err == nil:
		return nil, fmt.Errorf("%w: %s", accounts.ErrExists, name)
	case errors.Is(err, accounts.ErrNoAccount):
		return cookies, nil
	default:
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}
}

// testYouTube checks a YouTube source: yt-dlp runs, and with an account, the account's
// playlists list. A Google account's credentials are read without being changed.
//
// Parameters:
//   - ctx: bounds the check.
//   - out: where the result is reported.
//   - acct: the source.
//   - opts: builds the source, and opens the secrets store for a Google account.
//
// Returns:
//   - error: [ytdlp.ErrNoYtdlp], a failure matching [sources.ErrSignIn] that names the commands
//     that sign in again, or the check's failure.
func testYouTube(ctx context.Context, out io.Writer, acct *accounts.Account, opts *Options) error {
	var creds secrets.Store

	if len(acct.Fields) > 0 {
		store, err := opts.Secrets(ctx)
		if err != nil {
			return err
		}

		creds = readOnlySecrets{store: store}
	}

	src, err := opts.YouTube(ctx, creds, acct)
	if err == nil {
		var described string

		described, err = src.Describe(ctx)
		if err == nil {
			return write(out, "%s works (%s).\n", acct.Name, described)
		}
	}

	if errors.Is(err, sources.ErrSignIn) {
		return fmt.Errorf("test %s: %w (sign in again on its card in gofi's Sources view, or run gofi "+
			"source edit %s --google)", acct.Name, err, acct.Name)
	}

	return fmt.Errorf("test %s: %w", acct.Name, err)
}

// ytdlpVersion finds yt-dlp and asks it for its version.
//
// Parameters:
//   - ctx: bounds the run.
//   - opts: finds yt-dlp.
//
// Returns:
//   - string: the version.
//   - error: [ytdlp.ErrNoYtdlp] with what to do, or the run's failure.
func ytdlpVersion(ctx context.Context, opts *Options) (string, error) {
	runner, err := opts.Ytdlp()
	if err != nil {
		return "", fmt.Errorf("%w (install yt-dlp, then try again)", err)
	}

	version, err := runner.Version(ctx)
	if err != nil {
		return "", fmt.Errorf("check yt-dlp: %w", err)
	}

	return version, nil
}
