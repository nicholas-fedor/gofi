// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// errYouTubeEditModes is returned when source edit is asked to both set and clear a way to reach
// a YouTube account, or for --no-account with another way.
var errYouTubeEditModes = errors.New("choose --cookies-from-browser or --no-cookies, --google or --no-google " +
	"or --forget-google, and --no-account alone or with --forget-google")

// editYouTube changes how a YouTube source reaches the account, in place. A browser's cookies
// and a Google account each turn on or off on their own, and a way the edit does not name stays
// as it is. A Google account turned off keeps its client and refresh token, unused, and --google
// turns it on again with them, with no new sign-in. The secrets store opens only to sign in to a
// Google account the source keeps no sign-in for, or uses already, and to delete a forgotten
// one's client and refresh token.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the Google code is reported.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//   - opts: opens the secrets store, asks for the client and signs in.
//
// Returns:
//   - string: how the source reaches the account now, or "" when only the name changes.
//   - error: errNotApproved, a sign-in failure, or the database or secrets failure.
func editYouTube(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if !editsYouTubeLogin(change) {
		return "", nil
	}

	in, err := youTubeInputs(change)
	if err != nil {
		return "", err
	}

	kind := youtubeKind(opts, change.Poll)
	was, err := youtube.LoginOf(acct)
	signedIn := err == nil && was.Google

	var updated accounts.Account

	switch {
	case change.Google && (signedIn || !youtube.KeepsGoogle(acct)):
		return editGoogle(ctx, out, sess, acct, change, in, opts)
	case change.ForgetGoogle:
		updated, err = forgetGoogle(ctx, sess, kind, acct, in, opts)
	default:
		updated, err = accounts.Revise(ctx, sess.Store, nil, kind, acct, youtube.MethodNone, in, opts.HTTP)
	}

	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return youTubeSummary(&updated)
}

// checkYouTubeEdit refuses a YouTube edit that both sets and clears a way to reach the account,
// or names a browser or profile gofi does not read, before anything is asked.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - error: errYouTubeEditModes, [browsers.ErrUnknown], [browsers.ErrBadProfile] or
//     [browsers.ErrForkProfilePath].
func checkYouTubeEdit(change *edit) error {
	if youTubeEditClashes(change) {
		return errYouTubeEditModes
	}

	_, err := editedCookies(change)

	return err
}

// youTubeEditClashes reports whether a YouTube edit both sets and clears a way to reach the
// account, or names --no-account with another way but --forget-google.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - bool: whether its flags clash.
func youTubeEditClashes(change *edit) bool {
	cookies := change.Cookies != ""

	switch {
	case cookies && change.NoCookies, change.Google && (change.NoGoogle || change.ForgetGoogle):
		return true
	case change.NoAccount:
		return cookies || change.NoCookies || change.Google || change.NoGoogle
	default:
		return false
	}
}

// editsYouTubeLogin reports whether an edit changes how a YouTube source reaches the account.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - bool: whether any of its YouTube flags is set.
func editsYouTubeLogin(change *edit) bool {
	return change.Cookies != "" || change.NoCookies || change.Google || change.NoGoogle || change.ForgetGoogle ||
		change.NoAccount
}

// youTubeInputs returns what an edit's flags give a YouTube source: the browser and profile
// --cookies-from-browser names, or none for --no-cookies and --no-account, and its Google account
// on for --google, or off for --no-google, --forget-google and --no-account. A way the flags do
// not name is left out, so the source keeps it.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - *signin.Inputs: the inputs.
//   - error: as [browsers.ParseCookies] returns.
func youTubeInputs(change *edit) (*signin.Inputs, error) {
	cookies, err := editedCookies(change)
	if err != nil {
		return nil, err
	}

	in := &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}}
	if cookies != nil || change.NoCookies || change.NoAccount {
		in = youtube.CookiesInputs(cookies)
	}

	switch {
	case change.Google:
		in.Text[youtube.FieldGoogle] = youtube.GoogleOn
	case change.NoGoogle || change.ForgetGoogle || change.NoAccount:
		in.Text[youtube.FieldGoogle] = youtube.GoogleOff
	default:
	}

	return in, nil
}

// editedCookies reads the browser and profile an edit names.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil when the edit names none.
//   - error: as [browsers.ParseCookies] returns.
func editedCookies(change *edit) (*browsers.Cookies, error) {
	if change.Cookies == "" {
		return nil, nil //nolint:nilnil // An edit that names no browser is no failure.
	}

	cookies, err := browsers.ParseCookies(change.Cookies)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return &cookies, nil
}

// forgetGoogle records a YouTube source's new sign-in without its Google account, with the
// cookies the edit leaves it, and deletes the account's client and refresh token, opening the
// secrets store only when the source keeps them.
//
// Parameters:
//   - ctx: bounds the write and the deletes.
//   - sess: the session.
//   - kind: the YouTube kind, which works out the cookies the edit leaves.
//   - acct: the source.
//   - in: what the edit gives.
//   - opts: opens the secrets store.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: the secrets store failure, or as [youtube.ForgetGoogle] returns.
func forgetGoogle(
	ctx context.Context, sess *session.Session, kind youtube.Kind, acct *accounts.Account, in *signin.Inputs,
	opts *options,
) (accounts.Account, error) {
	edited, err := kind.Revise(acct, in)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // The caller names the source.
	}

	login, err := youtube.LoginOf(&edited)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // The caller names the source.
	}

	var store secrets.Store

	if len(acct.Fields) > 0 {
		store, err = opts.Secrets(ctx)
		if err != nil {
			return accounts.Account{}, err
		}
	}

	//nolint:wrapcheck // The caller names the source.
	return youtube.ForgetGoogle(ctx, sess.Store, store, acct, login.Cookies)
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
//   - change: the timing.
//   - in: the browser and profile the source is to read cookies from.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: how the source reaches the account now.
//   - error: errNotApproved, a sign-in failure, or the database or secrets failure.
func editGoogle(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit,
	in *signin.Inputs, opts *options,
) (string, error) {
	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	flow, prompt, err := beginGoogleAgain(ctx, youtubeKind(opts, change.Poll), in, store, acct, opts)
	if err != nil {
		return "", err
	}

	defer func() { _ = flow.Close() }()

	timing := youTubeLogin{Cookies: "", Poll: change.Poll, Wait: change.Wait, Google: true}

	found, err := waitGoogle(ctx, out, flow, &prompt, &timing)
	if err != nil {
		return "", err
	}

	relinked, err := accounts.RecordAgain(ctx, sess.Store, store, acct, &found)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return youTubeSummary(&relinked)
}

// youTubeSummary describes how a YouTube source reaches the account, as source edit reports it.
//
// Parameters:
//   - acct: the source.
//
// Returns:
//   - string: such as cookies from Zen (Work), or cookies from Brave · Google account · nick.
//   - error: as [youtube.LoginOf] returns.
func youTubeSummary(acct *accounts.Account) (string, error) {
	login, err := youtube.LoginOf(acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return login.Summary(), nil
}
