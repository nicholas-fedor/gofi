// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Kind adds YouTube sources for the accounts manager and the source commands, which reach
// YouTube as an anonymous viewer, through a browser's cookies, through a Google account, or
// through both, and builds their sources, which keep playlists alone and play through yt-dlp.
type Kind struct {
	// Find looks for yt-dlp, as [ytdlp.FindRunner] does.
	Find func() (*ytdlp.Runner, error)
	// Ends are where the sources reach Google and the media, the zero Endpoints for their own.
	Ends Endpoints
	// Poll is how long a Google sign-in waits between its checks for approval, or 0 for as often
	// as Google asks.
	Poll time.Duration
}

// The sign-in methods of a YouTube source, the edit's fields, and its name.
const (
	// Name is what gofi calls a YouTube source named after its kind, and the name a YouTube
	// source added gets.
	Name = "YouTube"
	// MethodNone reaches YouTube as an anonymous viewer.
	MethodNone = "none"
	// MethodCookies reaches YouTube through the session of the browser [FieldBrowser] names.
	MethodCookies = "cookies"
	// MethodGoogle signs in to a Google account through the device flow, with the OAuth client
	// [FieldClientID] and [FieldClientSecret] give, or the one a source signed in to again keeps.
	MethodGoogle = "google"
	// FieldBrowser is the browser yt-dlp reads cookies from, or "" for none. An edit or a
	// sign-in again that leaves it out keeps the source's cookies.
	FieldBrowser = "browser"
	// FieldProfile is the browser's profile, or "" for its default one.
	FieldProfile = "profile"
	// FieldGoogle is on to use the Google account a source keeps, or off to keep it unused. An
	// edit that leaves it out keeps the source's choice.
	FieldGoogle = "use-google"
	// GoogleOn turns the Google account on, as [FieldGoogle]'s value.
	GoogleOn = "on"
	// GoogleOff keeps the Google account unused, as [FieldGoogle]'s value.
	GoogleOff = "off"
	// host is what the sidebar names a YouTube source's host.
	host = "youtube.com"
)

var (
	// YouTube sources are a kind of source the accounts manager adds.
	_ accounts.Kind = Kind{}
	// A Google sign-in is a flow of two steps.
	_ signin.Flow = (*googleFlow)(nil)
)

// Begin starts adding a YouTube source with method, or signing an existing one in to a Google
// account again: with no account or cookies, the flow's only step finds yt-dlp, and with a
// Google account, it signs in through the device flow.
//
// Parameters:
//   - _: unused, since nothing is sent before the first step.
//   - method: [MethodNone], [MethodCookies] or [MethodGoogle].
//   - in: the browser and profile, and for a Google account the OAuth client, or none for a
//     source that keeps one.
//   - existing: the source signed in to again, or nil for a new one.
//   - creds: the secrets store with the existing source's OAuth client, or nil.
//   - client: sends the calls.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], or [browsers.ErrUnknown] or [browsers.ErrBadProfile] for
//     cookies gofi cannot read.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, existing *accounts.Account, creds secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	cookies, err := cookiesOf(existing, in)
	if err != nil {
		return nil, err
	}

	switch method {
	case MethodNone:
		return k.found(&Login{Cookies: nil, Channel: "", Google: false}), nil
	case MethodCookies:
		if cookies == nil {
			return nil, fmt.Errorf("%w: no browser", browsers.ErrUnknown)
		}

		return k.found(&Login{Cookies: cookies, Channel: "", Google: false}), nil
	case MethodGoogle:
		id, secret := in.Secrets[FieldClientID], in.Secrets[FieldClientSecret]
		start := func(ctx context.Context) (*googleLink, error) {
			return startGoogle(ctx, client, k.Ends.Google, id, secret)
		}

		if existing != nil && id.Empty() && secret.Empty() {
			start = func(ctx context.Context) (*googleLink, error) {
				return startGoogleAgain(ctx, client, k.Ends.Google, creds, existing)
			}
		}

		return &googleFlow{start: start, find: k.Find, link: nil, cookies: cookies, poll: k.Poll, done: false}, nil
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}
}

// Check builds the source of a YouTube account and checks that yt-dlp runs, and with an
// account, that the account's playlists list.
//
// Parameters:
//   - ctx: bounds the calls.
//   - acct: the account.
//   - _: the stored credential fields, which the source reads itself.
//   - creds: the secrets store with a Google account's sign-in, or nil.
//   - client: sends the calls.
//
// Returns:
//   - signin.Result: the summary, such as yt-dlp 2026.08.19, cookies from Firefox, 14
//     playlists.
//   - error: [ytdlp.ErrNoYtdlp], or the check's failure, which matches [source.ErrSignIn] when
//     signing in again fixes it.
func (k Kind) Check(
	ctx context.Context, acct *accounts.Account, _ map[string]secrets.Secret, creds secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	runner, err := k.Find()
	if err != nil {
		return signin.Result{}, err
	}

	src, err := Connect(ctx, creds, acct, runner, client, k.Ends)
	if err != nil {
		return signin.Result{}, err
	}

	summary, err := src.Describe(ctx)
	if err != nil {
		return signin.Result{}, err
	}

	return signin.Result{
		Secrets: nil, Extra: acct.Extra, Name: Name, URL: acct.URL, User: acct.User, Software: "",
		Summary: summary, Albums: signin.UnknownCount,
	}, nil
}

// Connect builds the source of a YouTube account, which keeps playlists alone and searches. It
// also fetches thumbnails, reads the links the user names, and knows which videos cannot play.
// One whose yt-dlp is not installed, or whose sign-in cannot be read, fails every listing and
// search with the reason, and its status says why. A source named youtube shows as YouTube.
//
// Parameters:
//   - ctx: bounds a Google account's credential reads.
//   - acct: the account.
//   - creds: the secrets store with a Google account's sign-in, or nil for a source that keeps
//     none.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the source.
func (k Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	conn := source.Connection{
		Open: nil, Seek: nil, Warm: nil, Report: nil,
		Browser: nil, Lists: nil, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil, Avail: nil,
		Refresh: nil, Test: nil, Err: nil, Sorts: []media.AlbumSort{media.SortAdded},
		Key: acct.Key(), Name: acct.DisplayName(), Kind: acct.Kind, Host: host,
		Status: source.StatusUnchecked, InSearch: acct.InSearch, PlaylistsOnly: true,
	}

	runner, err := k.Find()

	var src *Source

	if err == nil {
		src, err = Connect(ctx, creds, acct, runner, client, k.Ends)
	}

	if err != nil {
		down := source.Unreachable{Err: err}

		conn.Err, conn.Status = err, source.StatusOf(err)
		conn.Browser, conn.Lists, conn.Searcher = down, down, down

		return conn
	}

	conn.Browser, conn.Lists, conn.Searcher, conn.Art, conn.Link = src, src, src, src, src
	conn.Test = func(ctx context.Context) (source.Tested, error) {
		_, err := src.Describe(ctx)

		return source.Tested{User: "", Playlists: 0, Counted: false}, err
	}
	conn.Player = source.Player{Open: src, Seek: src, Warm: src, Report: nil}

	return conn
}

// Keeps reports whether a sign-in with method keeps credentials: a Google account's OAuth client
// and refresh token do, and an anonymous viewer and a browser's cookies keep none.
//
// Parameters:
//   - method: the sign-in method.
//
// Returns:
//   - bool: whether the method keeps credentials.
func (Kind) Keeps(method string) bool {
	return method == MethodGoogle
}

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: no account, then a browser's cookies, then a Google account, which can
//     read a browser's cookies too.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: MethodNone, Label: "No account", Fields: []signin.Field{}},
		{Name: MethodCookies, Label: "Browser cookies", Fields: []signin.Field{
			{Name: FieldBrowser, Label: "Browser", Secret: false, Optional: false},
			{Name: FieldProfile, Label: "Profile", Secret: false, Optional: true},
		}},
		{Name: MethodGoogle, Label: "Google account", Fields: []signin.Field{
			{Name: FieldBrowser, Label: "Browser", Secret: false, Optional: true},
			{Name: FieldProfile, Label: "Profile", Secret: false, Optional: true},
			{Name: FieldClientID, Label: "Client ID", Secret: true, Optional: false},
			{Name: FieldClientSecret, Label: "Client secret", Secret: true, Optional: false},
		}},
	}
}

// Revise returns the account as an edit that adds no new Google sign-in leaves it: reading the
// cookies of the browser [FieldBrowser] names, or none, and using the Google account it keeps or
// not, as [FieldGoogle] says. A field the edit leaves out keeps the account's choice, and an
// account that records a sign-in gofi cannot read starts again from no account. Turning Google
// off keeps its client and refresh token, unused, and the channel name.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - accounts.Account: the account after the edit.
//   - error: [ErrGoogleLink] to turn on a Google account the source keeps no sign-in for, or
//     [browsers.ErrUnknown] or [browsers.ErrBadProfile] for cookies gofi cannot read.
func (Kind) Revise(acct *accounts.Account, in *signin.Inputs) (accounts.Account, error) {
	was, err := LoginOf(acct)
	if err != nil {
		was = Login{Cookies: nil, Channel: "", Google: false}
	}

	cookies, err := cookiesOf(acct, in)
	if err != nil {
		return accounts.Account{}, err
	}

	login := Login{Cookies: cookies, Channel: acct.User, Google: was.Google}
	if google, ok := in.Text[FieldGoogle]; ok {
		login.Google = google == GoogleOn
	}

	if login.Google && !KeepsGoogle(acct) {
		return accounts.Account{}, ErrGoogleLink
	}

	edited := *acct

	edited.Extra = login.extra()

	return edited, nil
}

// found returns a sign-in whose only step finds yt-dlp and hands out login.
//
// Parameters:
//   - login: how the source reaches YouTube.
//
// Returns:
//   - signin.Flow: the sign-in.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) found(login *Login) signin.Flow {
	return signin.Once(func(context.Context) (signin.Result, error) {
		_, err := k.Find()
		if err != nil {
			return signin.Result{}, err
		}

		return result(login, nil), nil
	})
}

// CookiesInputs returns the inputs of a sign-in or an edit that reads cookies from the browser
// and profile cookies names, or reads none, with no credentials yet.
//
// Parameters:
//   - cookies: the browser and profile, or nil for none.
//
// Returns:
//   - *signin.Inputs: the inputs, whose Secrets take a Google account's client.
func CookiesInputs(cookies *browsers.Cookies) *signin.Inputs {
	text := map[string]string{FieldBrowser: ""}
	if cookies != nil {
		text[FieldBrowser], text[FieldProfile] = cookies.Browser, cookies.Profile
	}

	return &signin.Inputs{Text: text, Secrets: map[string]secrets.Secret{}}
}

// cookiesOf returns the browser and profile a sign-in or an edit reads cookies from: the ones in
// gives, none when it gives an empty browser, or the existing source's when it gives none.
//
// Parameters:
//   - existing: the source, or nil for a new one.
//   - in: what the sign-in or the edit gives.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil for none.
//   - error: [browsers.ErrUnknown] or [browsers.ErrBadProfile].
func cookiesOf(existing *accounts.Account, in *signin.Inputs) (*browsers.Cookies, error) {
	browser, given := in.Text[FieldBrowser]
	if !given {
		return keptCookies(existing), nil
	}

	if browser == "" {
		return nil, nil //nolint:nilnil // A sign-in or an edit without cookies is no failure.
	}

	cookies, err := browsers.NewCookies(browser, in.Text[FieldProfile])
	if err != nil {
		return nil, err //nolint:wrapcheck // The browsers error is the message the commands and the TUI show.
	}

	return &cookies, nil
}

// keptCookies returns the browser and profile a source reads cookies from.
//
// Parameters:
//   - acct: the source, or nil.
//
// Returns:
//   - *browsers.Cookies: a copy of the browser and profile, or nil for no source, a source that
//     reads no cookies, or one that records a sign-in gofi cannot read.
func keptCookies(acct *accounts.Account) *browsers.Cookies {
	if acct == nil {
		return nil
	}

	login, err := LoginOf(acct)
	if err != nil {
		return nil
	}

	return cloneCookies(login.Cookies)
}

// result returns what a sign-in found: the login's details, the credentials, a name after
// YouTube, and the login's summary.
//
// Parameters:
//   - login: how the source reaches the account.
//   - fields: a Google account's OAuth client and refresh token, or nil.
//
// Returns:
//   - signin.Result: the result.
func result(login *Login, fields map[string]secrets.Secret) signin.Result {
	return signin.Result{
		Secrets: fields, Extra: login.extra(), Name: Name, URL: Home, User: login.Channel, Software: "",
		Summary: login.Summary(), Albums: signin.UnknownCount,
	}
}
