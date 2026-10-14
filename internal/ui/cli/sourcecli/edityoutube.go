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

// ErrYouTubeEditModes is returned when source edit is asked to both set and clear a way to reach
// a YouTube account, or for --no-account with another way.
var ErrYouTubeEditModes = errors.New("choose --cookies-from-browser or --no-cookies, --google or --no-google, " +
	"and --no-account alone")

// checkYouTubeEdit refuses a YouTube edit that both sets and clears a way to reach the account,
// or names a browser or profile gofi does not read, before anything is asked.
//
// Parameters:
//   - edit: what changes.
//
// Returns:
//   - error: [ErrYouTubeEditModes], [youtube.ErrBadBrowser], [youtube.ErrBadProfile] or
//     [youtube.ErrForkProfilePath].
func checkYouTubeEdit(edit *Edit) error {
	if youTubeEditClashes(edit) {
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

// youTubeEditClashes reports whether a YouTube edit both sets and clears a way to reach the
// account, or names --no-account with another way.
//
// Parameters:
//   - edit: what changes.
//
// Returns:
//   - bool: whether its flags clash.
func youTubeEditClashes(edit *Edit) bool {
	cookies := edit.Cookies != ""

	switch {
	case cookies && edit.NoCookies, edit.Google && edit.NoGoogle:
		return true
	case edit.NoAccount:
		return cookies || edit.NoCookies || edit.Google || edit.NoGoogle
	default:
		return false
	}
}

// editsYouTubeLogin reports whether an edit changes how a YouTube source reaches the account.
//
// Parameters:
//   - edit: what changes.
//
// Returns:
//   - bool: whether any of its YouTube flags is set.
func editsYouTubeLogin(edit *Edit) bool {
	return edit.Cookies != "" || edit.NoCookies || edit.Google || edit.NoGoogle || edit.NoAccount
}

// editedLogin returns how a YouTube source reaches the account after an edit that names no new
// Google sign-in: the cookies it names, or none when it clears them, and the Google account the
// source has unless it leaves it. A way the edit does not name stays as it is.
//
// Parameters:
//   - acct: the source.
//   - edit: what changes, checked by checkYouTubeEdit.
//
// Returns:
//   - youtube.Login: the sign-in, whose Google is set to keep the source's Google account.
//   - error: as [youtube.ParseCookies] returns.
func editedLogin(acct *accounts.Account, edit *Edit) (youtube.Login, error) {
	// An account that records a sign-in gofi cannot read starts again from no account.
	was, err := youtube.LoginOf(acct)
	if err != nil {
		was = youtube.Login{Cookies: nil, Channel: "", Google: false}
	}

	login := youtube.Login{Cookies: was.Cookies, Channel: "", Google: was.Google && !edit.NoGoogle && !edit.NoAccount}

	switch {
	case edit.Cookies != "":
		cookies, parseErr := youtube.ParseCookies(edit.Cookies)
		if parseErr != nil {
			return youtube.Login{}, parseErr //nolint:wrapcheck // The caller names the source.
		}

		login.Cookies = &cookies
	case edit.NoCookies || edit.NoAccount:
		login.Cookies = nil
	default:
		// The cookies stay as they are.
	}

	return login, nil
}

// editYouTube changes how a YouTube source reaches the account, in place. A browser's cookies
// and a Google account each turn on or off on their own, and a way the edit does not name stays
// as it is. The secrets store opens only to sign in to a Google account, or to delete one's
// client and refresh token when the source leaves it.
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
	if !editsYouTubeLogin(edit) {
		return "", nil
	}

	login, err := editedLogin(acct, edit)
	if err != nil {
		return "", err
	}

	if edit.Google {
		return editGoogle(ctx, out, sess, acct, edit, login.Cookies, opts)
	}

	var store secrets.Store

	if len(acct.Fields) > 0 && !login.Google {
		store, err = opts.Secrets(ctx)
		if err != nil {
			return "", err
		}
	}

	updated, err := youtube.Update(ctx, sess.Store, store, acct, login)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return summary(&updated)
}

// editGoogle signs a YouTube source in to a Google account through the device flow, with the
// client a Google account keeps, or one asked for on the terminal, then stores the client and
// the refresh token for it, with the browser cookies it is to read.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the code is reported.
//   - sess: the session.
//   - acct: the source.
//   - edit: the timing.
//   - cookies: the browser and profile the source reads cookies from, or nil for none.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: how the source reaches the account now.
//   - error: [ErrNotApproved], a sign-in failure, or the database or secrets failure.
func editGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, edit *Edit,
	cookies *youtube.Cookies, opts *Options,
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

	relinked, err := link.RelinkWith(ctx, sess.Store, store, acct, cookies)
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
//   - string: such as cookies from Zen (Work), or cookies from Brave · Google account · nick.
//   - error: as [youtube.LoginOf] returns.
func summary(acct *accounts.Account) (string, error) {
	login, err := youtube.LoginOf(acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return login.Summary(), nil
}
