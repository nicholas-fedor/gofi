// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"io"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// ErrYouTubeEditModes is returned when source edit is asked for two ways to reach a YouTube
// account.
var ErrYouTubeEditModes = errors.New("choose one of --cookies-from-browser, --google and --no-account")

// checkYouTubeEdit refuses a YouTube edit that asks for two modes, or names a browser or profile
// gofi does not read, before anything is asked.
//
// Parameters:
//   - edit: what changes.
//
// Returns:
//   - error: [ErrYouTubeEditModes], [youtube.ErrBadBrowser], [youtube.ErrBadProfile] or
//     [youtube.ErrForkProfilePath].
func checkYouTubeEdit(edit *Edit) error {
	modes := 0

	for _, chosen := range []bool{edit.Cookies != "", edit.Google, edit.NoAccount} {
		if chosen {
			modes++
		}
	}

	if modes > 1 {
		return ErrYouTubeEditModes
	}

	if edit.Cookies != "" {
		_, err := youtube.ParseCookies(edit.Cookies)
		if err != nil {
			return err //nolint:wrapcheck // The caller names the source.
		}
	}

	return nil
}

// editYouTube switches a YouTube source to no account, a browser's cookies or a Google account,
// in place. The secrets store opens only for a Google account, or to delete one's client and
// refresh token when the source leaves it.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the Google code is reported.
//   - sess: the session.
//   - acct: the source.
//   - edit: what changes.
//   - opts: opens the secrets store, asks for the client and signs in.
//
// Returns:
//   - string: how the source reaches the account now, or "" when only the name changes.
//   - error: [ErrNotApproved], a sign-in failure, or the database or secrets failure.
func editYouTube(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, edit *Edit, opts *Options,
) (string, error) {
	login := youtube.Login{Cookies: youtube.Cookies{Browser: "", Profile: ""}, Channel: "", Mode: youtube.ModeNone}

	switch {
	case edit.Google:
		return editGoogle(ctx, out, sess, acct, edit, opts)
	case edit.Cookies != "":
		cookies, err := youtube.ParseCookies(edit.Cookies)
		if err != nil {
			return "", err //nolint:wrapcheck // The caller names the source.
		}

		login.Cookies, login.Mode = cookies, youtube.ModeCookies
	case edit.NoAccount:
		// The anonymous viewer's sign-in is the zero one above.
	default:
		return "", nil
	}

	var store secrets.Store

	if len(acct.Fields) > 0 {
		opened, err := opts.Secrets(ctx)
		if err != nil {
			return "", err
		}

		store = opened
	}

	updated, err := youtube.Update(ctx, sess.Store, store, acct, login)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return summary(&updated)
}

// editGoogle signs a YouTube source in to a Google account through the device flow, with the
// client a Google account keeps, or one asked for on the terminal, then stores the client and
// the refresh token for it.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the code is reported.
//   - sess: the session.
//   - acct: the source.
//   - edit: the timing.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: how the source reaches the account now.
//   - error: [ErrNotApproved], a sign-in failure, or the database or secrets failure.
func editGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, edit *Edit, opts *Options,
) (string, error) {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	link, err := startGoogleAgain(ctx, store, acct, opts)
	if err != nil {
		return "", err
	}

	timing := YouTubeLogin{Cookies: "", Poll: edit.Poll, Wait: edit.Wait, Google: true}

	err = approveGoogle(ctx, out, link, &timing)
	if err != nil {
		return "", err
	}

	relinked, err := link.Relink(ctx, sess.Store, store, acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return summary(&relinked)
}

// summary describes how a YouTube source reaches the account, as source edit reports it.
//
// Parameters:
//   - acct: the source.
//
// Returns:
//   - string: such as cookies from Zen (Work).
//   - error: as [youtube.LoginOf] returns.
func summary(acct *accounts.Account) (string, error) {
	login, err := youtube.LoginOf(acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return login.Summary(), nil
}
