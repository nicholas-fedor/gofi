// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Kind adds YouTube sources for the accounts manager and the source commands, and builds their
// sources. A source uses YouTube as an anonymous viewer, through a browser's cookies, through
// a Google account, or through both. It keeps playlists alone and plays through yt-dlp.
type Kind struct {
	// Find looks for yt-dlp, as [ytdlp.FindRunner] does.
	Find func() (*ytdlp.Runner, error)
	// Ends are the servers the sources use for Google and the media, the zero Endpoints for their
	// own.
	Ends Endpoints
}

// The host the sidebar shows for a YouTube source, and the name of a source.
const (
	// host is the host the sidebar shows for a YouTube source.
	host = "youtube.com"
	// name is what gofi calls a YouTube source named after its kind, and the name a YouTube
	// source added gets.
	name = "YouTube"
)

// errGoogleLink is returned by [Kind.Revise] for an edit that turns on a Google account the
// source keeps no credentials for, which signs in through the device flow.
var errGoogleLink = errors.New("a Google account signs in through the device flow")

var (
	// YouTube sources are a kind of source the accounts manager adds.
	_ accounts.Kind = Kind{}
	// A Google sign-in is a flow of two steps.
	_ signin.Flow = (*googleFlow)(nil)
)

// Begin starts adding a YouTube source with method, or signing an existing one in to a Google
// account again. With no account or cookies, the flow's only step finds yt-dlp. With a Google
// account, the flow signs in through the device flow.
//
// Parameters:
//   - _: unused, since nothing is sent before the first step.
//   - method: [signin.MethodNone], [signin.MethodCookies] or [signin.MethodGoogle].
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
	case signin.MethodNone:
		return k.found(&youtubelogin.Login{Cookies: nil, Channel: "", Google: false}), nil
	case signin.MethodCookies:
		if cookies == nil {
			return nil, fmt.Errorf("%w: no browser", browsers.ErrUnknown)
		}

		return k.found(&youtubelogin.Login{Cookies: cookies, Channel: "", Google: false}), nil
	case signin.MethodGoogle:
		id, secret := in.Secrets[signin.FieldClientID], in.Secrets[signin.FieldClientSecret]
		start := func(ctx context.Context) (*google.Link, error) {
			return google.Start(ctx, client, k.Ends.Google, id, secret)
		}

		if existing != nil && id.Empty() && secret.Empty() {
			start = func(ctx context.Context) (*google.Link, error) {
				return google.StartAgain(ctx, client, k.Ends.Google, creds, existing)
			}
		}

		return &googleFlow{start: start, find: k.Find, link: nil, cookies: cookies, done: false}, nil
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
//   - error: [toolchain.ErrNoYtdlp], or the check's failure, which matches [source.ErrSignIn] when
//     signing in again fixes it.
func (k Kind) Check(
	ctx context.Context, acct *accounts.Account, _ map[string]secrets.Secret, creds secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	runner, err := k.Find()
	if err != nil {
		return signin.Result{}, err
	}

	src, err := connect(ctx, creds, acct, runner, client, k.Ends)
	if err != nil {
		return signin.Result{}, err
	}

	summary, err := src.describe(ctx)
	if err != nil {
		return signin.Result{}, err
	}

	return signin.Result{
		Secrets: nil, Extra: acct.Extra, Name: name, URL: acct.URL, User: acct.User, Software: "",
		Summary: summary, Albums: signin.UnknownCount,
	}, nil
}

// Connect builds the source of a YouTube account, which keeps playlists alone and searches. It
// also fetches thumbnails and reads the links the user names. Its listings leave out the videos
// its viewer cannot play, such as those that need an account for a source signed in to none.
// When yt-dlp is missing or the sign-in cannot be read, every listing and search of the source
// fails with the reason, and the source's status says why. A source named "youtube" shows as
// YouTube.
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
	label := k.Declaration().Label
	conn := source.Connection{
		Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false, Editor: nil,
		Browser: nil, Lists: nil, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil, Avail: nil, File: nil,
		PlayCount: nil, Lyrics: nil, Genres: nil, Decades: nil, Refresh: nil, Mirror: nil, Stars: nil,
		Test: nil, Err: nil,
		Sorts: []catalog.AlbumSort{catalog.SortAdded}, Reversible: nil, ArtistSorts: nil, TrackSorts: nil,
		PlaylistSorts: nil,
		Paging:        catalog.Paging{Rows: 0, Local: false},
		Key:           acct.Key(), Name: acct.DisplayName(label), Kind: acct.Kind, Label: label, Host: host,
		Status: source.StatusUnchecked, InSearch: acct.InSearch, PlaylistsOnly: true,
	}

	runner, err := k.Find()

	var src *service

	if err == nil {
		src, err = connect(ctx, creds, acct, runner, client, k.Ends)
	}

	if err != nil {
		down := source.Unreachable{Err: err}

		conn.Err, conn.Status = err, source.StatusOf(err)
		conn.Browser, conn.Lists, conn.Searcher = down, down, down

		return conn
	}

	conn.Browser, conn.Lists, conn.Searcher, conn.Art, conn.Link = src, src, src, src, src
	conn.PlaylistSorts = src.playlistSorts()
	conn.Test = func(ctx context.Context) (source.Tested, error) {
		_, err := src.describe(ctx)

		return source.Tested{User: "", Playlists: 0, Counted: false}, err
	}
	conn.Player = source.Player{Open: src, Seek: src, Warm: src.resolver, Report: nil, Live: false}

	return conn
}

// Keeps reports whether a sign-in with method keeps credentials. A Google account keeps its
// OAuth client and refresh token. An anonymous viewer and a browser's cookies keep none.
//
// Parameters:
//   - method: the sign-in method.
//
// Returns:
//   - bool: whether the method keeps credentials.
func (Kind) Keeps(method string) bool {
	return method == signin.MethodGoogle
}

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: no account, then a browser's cookies, then a Google account, which can
//     read a browser's cookies too.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: signin.MethodNone, Label: "No account", Page: "", Redirect: "", Fields: []signin.Field{}},
		{Name: signin.MethodCookies, Label: "Browser cookies", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: youtubelogin.FieldBrowser, Label: "Browser", Secret: false, Optional: false,
				EditRequired: false, Kept: false,
			},
			{
				Name: youtubelogin.FieldProfile, Label: "Profile", Secret: false, Optional: true,
				EditRequired: false, Kept: false,
			},
		}},
		{
			Name: signin.MethodGoogle, Label: "Google account", Page: google.DevicePage, Redirect: "",
			Fields: []signin.Field{
				{
					Name: youtubelogin.FieldBrowser, Label: "Browser", Secret: false, Optional: true,
					EditRequired: false, Kept: false,
				},
				{
					Name: youtubelogin.FieldProfile, Label: "Profile", Secret: false, Optional: true,
					EditRequired: false, Kept: false,
				},
				{
					Name: signin.FieldClientID, Label: "Client ID", Secret: true, Optional: false,
					EditRequired: false, Kept: false,
				},
				{
					Name: signin.FieldClientSecret, Label: "Client secret", Secret: true, Optional: false,
					EditRequired: false, Kept: false,
				},
			},
		},
	}
}

// Revise returns the account as an edit that adds no new Google sign-in leaves it. The account
// reads the cookies of the browser [youtubelogin.FieldBrowser] names, or none. It uses the Google
// account it keeps or not, as [youtubelogin.FieldGoogle] says. A field the edit leaves out keeps
// the account's choice. An account that records a sign-in gofi cannot read starts again from no
// account. Turning Google off keeps its client and refresh token, unused, and the channel name.
// Forgetting it drops the channel name, and the plan of the edit deletes the rest.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - accounts.Account: the account after the edit.
//   - error: an error to turn on a Google account the source keeps no sign-in for, since that
//     signs in through the device flow, or [browsers.ErrUnknown] or [browsers.ErrBadProfile] for
//     cookies gofi cannot read.
func (Kind) Revise(acct *accounts.Account, in *signin.Inputs) (accounts.Account, error) {
	was, err := youtubelogin.Of(acct)
	if err != nil {
		was = youtubelogin.Login{Cookies: nil, Channel: "", Google: false}
	}

	cookies, err := cookiesOf(acct, in)
	if err != nil {
		return accounts.Account{}, err
	}

	login := youtubelogin.Login{Cookies: cookies, Channel: acct.User, Google: was.Google}
	if turned, ok := in.Text[youtubelogin.FieldGoogle]; ok {
		login.Google = turned == youtubelogin.GoogleOn
	}

	if in.Text[youtubelogin.FieldGoogle] == youtubelogin.GoogleForget {
		login.Channel = ""
	}

	if login.Google && !youtubelogin.KeepsGoogle(acct) {
		return accounts.Account{}, errGoogleLink
	}

	edited := *acct

	edited.User, edited.Extra = login.Channel, login.Extra()

	return edited, nil
}

// found returns a sign-in whose only step finds yt-dlp and hands out login.
//
// Parameters:
//   - login: how the source signs in.
//
// Returns:
//   - signin.Flow: the sign-in.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) found(login *youtubelogin.Login) signin.Flow {
	return signin.Once(func(context.Context) (signin.Result, error) {
		_, err := k.Find()
		if err != nil {
			return signin.Result{}, err
		}

		return result(login, nil), nil
	})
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
	browser, given := in.Text[youtubelogin.FieldBrowser]
	if !given {
		return keptCookies(existing), nil
	}

	if browser == "" {
		return nil, nil //nolint:nilnil // A sign-in or an edit without cookies is no failure.
	}

	cookies, err := browsers.NewCookies(browser, in.Text[youtubelogin.FieldProfile])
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

	login, err := youtubelogin.Of(acct)
	if err != nil {
		return nil
	}

	return browsers.Clone(login.Cookies)
}

// result returns what a sign-in found: the login's details, the credentials, a name after
// YouTube, and the login's summary.
//
// Parameters:
//   - login: how the source signs in.
//   - fields: a Google account's OAuth client and refresh token, or nil.
//
// Returns:
//   - signin.Result: the result.
func result(login *youtubelogin.Login, fields map[string]secrets.Secret) signin.Result {
	return signin.Result{
		Secrets: fields, Extra: login.Extra(), Name: name, URL: links.Home, User: login.Channel, Software: "",
		Summary: login.Summary(), Albums: signin.UnknownCount,
	}
}
