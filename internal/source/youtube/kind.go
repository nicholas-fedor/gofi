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
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Kind adds YouTube sources for the accounts manager and the source commands, and builds their
// sources. A source uses YouTube as an anonymous viewer, through a browser's cookies, through a
// Google account, or through both. It keeps playlists alone.
type Kind struct {
	// Ytdlp runs yt-dlp, which the sources need only for browser cookies and for what YouTube does not
	// give gofi itself, such as live streams.
	Ytdlp *ytdlp.Runner
	// Ends are the servers the sources use for YouTube, Google, and the media, and the zero Endpoints
	// gives their own.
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

// errGoogleLink is returned by [Kind.Revise] for an edit that turns on a Google account the source
// keeps no credentials for, which signs in through the device flow.
var errGoogleLink = errors.New("a Google account signs in through the device flow")

var (
	// YouTube sources are a kind of source the accounts manager adds.
	_ accounts.Kind = Kind{}
	// A Google sign-in is a flow of two steps.
	_ signin.Flow = (*googleFlow)(nil)
)

// Begin starts adding a YouTube source with method, or signing an existing one in to a Google
// account again. With no account or cookies, the flow has one step, which needs nothing of the user.
// With a Google account, the flow signs in through the device flow.
//
// Parameters:
//   - method: [signin.MethodNone], [signin.MethodCookies], or [signin.MethodGoogle].
//   - in: the browser and profile, and for a Google account the OAuth client, or none for a
//     source that keeps one.
//   - existing: the source signed in to again, or nil for a new one.
//   - creds: the secrets store with the existing source's OAuth client, or nil.
//   - client: sends the calls.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], [browsers.ErrUnknown] or [browsers.ErrBadProfile] for
//     cookies gofi cannot read, or [toolchain.ErrNoYtdlp] for cookies the source did not read
//     before.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, existing *accounts.Account, creds secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	cookies, err := k.cookiesOf(existing, in)
	if err != nil {
		return nil, err
	}

	switch method {
	case signin.MethodNone:
		return signin.Once(func(ctx context.Context) (signin.Result, error) {
			login := youtubelogin.Login{Cookies: nil, Channel: "", Google: false}

			return signedIn(&login, nil, describeYtdlp(k.Ytdlp.Version(ctx))), nil
		}), nil
	case signin.MethodCookies:
		if cookies == nil {
			return nil, fmt.Errorf("%w: no browser", browsers.ErrUnknown)
		}

		return signin.Once(func(ctx context.Context) (signin.Result, error) {
			return k.cookiesResult(ctx, cookies)
		}), nil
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

		return &googleFlow{start: start, runner: k.Ytdlp, link: nil, cookies: cookies, done: false}, nil
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}
}

// Connect builds the source of a YouTube account, which keeps playlists alone and searches.
//
// It also fetches thumbnails and reads the links the user names. Its listings leave out the videos
// its viewer cannot play, such as those that need an account for a source signed in to none. Each
// listing is kept for ten minutes, or until the source's Refresh.
//
// When the sign-in cannot be read, every listing and search of the source fails with the reason, and
// the source's status says why. A source named "youtube" shows as YouTube.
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
		Check: nil, Test: nil, ServiceStatus: nil, Err: nil,
		Sorts: []catalog.AlbumSort{catalog.SortAdded}, Reversible: nil, ArtistSorts: nil, TrackSorts: nil,
		PlaylistSorts: nil,
		Paging:        catalog.Paging{Rows: 0, Local: false},
		Key:           acct.Key(), Revision: acct.Revision, Since: acct.Since,
		Name: acct.DisplayName(label), Kind: acct.Kind, Label: label, Host: host,
		Status: source.StatusUnchecked, InSearch: acct.InSearch, PlaylistsOnly: true,
	}

	src, err := connect(ctx, creds, acct, k.Ytdlp, client, k.Ends)
	if err != nil {
		down := source.Unreachable{Err: err}

		conn.Err, conn.Status = err, source.StatusOf(err)
		conn.Browser, conn.Lists, conn.Searcher = down, down, down

		return conn
	}

	conn.Browser, conn.Lists, conn.Searcher, conn.Art, conn.Link = src, src, src, src, src
	conn.PlaylistSorts, conn.Refresh = src.playlistSorts(), src.library.Forget
	conn.Check = src.answers
	conn.Test = func(ctx context.Context) (source.Tested, error) {
		found, err := src.verify(ctx)

		return source.Tested{Limits: found.limits(), User: "", Playlists: 0, Counted: false}, err
	}
	conn.Player = source.Player{Open: src, Seek: src, Warm: src.resolver, Report: nil, Live: false}

	return cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultRows)
}

// Keeps reports whether a sign-in with method keeps credentials. A Google account keeps its OAuth
// client and refresh token, and an anonymous viewer and a browser's cookies keep none.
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
//   - []signin.Method: no account, then a browser's cookies, then a Google account, which can read
//     a browser's cookies too.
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

// Revise returns the account as an edit that adds no new Google sign-in leaves it.
//
// The account reads the cookies of the browser [youtubelogin.FieldBrowser] names, or none, and uses
// the Google account it keeps or not. A field the edit leaves out keeps the account's choice.
//
// An account that records a sign-in gofi cannot read starts again from no account. Turning Google
// off keeps its client and refresh token, unused, and the channel name. Forgetting it drops the
// channel name, and the plan of the edit deletes the rest.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - accounts.Account: the account after the edit.
//   - error: an error to turn on a Google account the source keeps no sign-in for, since that signs
//     in through the device flow, [browsers.ErrUnknown] or [browsers.ErrBadProfile] for cookies gofi
//     cannot read, or [toolchain.ErrNoYtdlp] for cookies the source did not read before.
func (k Kind) Revise(acct *accounts.Account, in *signin.Inputs) (accounts.Account, error) {
	was, err := youtubelogin.Of(acct)
	if err != nil {
		was = youtubelogin.Login{Cookies: nil, Channel: "", Google: false}
	}

	cookies, err := k.cookiesOf(acct, in)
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

// SameLibrary reports that every YouTube account gives the same library, since a video has the same ID for
// each user and gofi sends no plays or favorites to the service.
//
// Returns:
//   - bool: true.
func (Kind) SameLibrary(_, _ *accounts.Account) bool {
	return true
}

// cookiesOf returns the browser and profile a sign-in or an edit reads cookies from. Those are the
// ones in gives, or the existing source's when it gives none. An empty browser in it means none.
//
// Only yt-dlp reads them, so cookies the source does not read yet need it installed.
//
// Parameters:
//   - existing: the source, or nil for a new one.
//   - in: what the sign-in or the edit gives.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil for none.
//   - error: [browsers.ErrUnknown], [browsers.ErrBadProfile], or [toolchain.ErrNoYtdlp].
func (k Kind) cookiesOf(existing *accounts.Account, in *signin.Inputs) (*browsers.Cookies, error) {
	kept := keptCookies(existing)

	browser, given := in.Text[youtubelogin.FieldBrowser]
	if !given {
		return kept, nil
	}

	if browser == "" {
		return nil, nil //nolint:nilnil // A sign-in or an edit without cookies is no failure.
	}

	cookies, err := browsers.NewCookies(browser, in.Text[youtubelogin.FieldProfile])
	if err != nil {
		return nil, err //nolint:wrapcheck // The browsers error is the message the commands and the TUI show.
	}

	if kept == nil || *kept != cookies {
		_, err = k.Ytdlp.Path()
		if err != nil {
			return nil, fmt.Errorf("read browser cookies: %w", err)
		}
	}

	return &cookies, nil
}

// cookiesResult returns what a sign-in with a browser's cookies found, once yt-dlp runs.
//
// Parameters:
//   - ctx: bounds the run.
//   - cookies: the browser and profile.
//
// Returns:
//   - signin.Result: the result.
//   - error: the failure of the run that prints yt-dlp's version.
func (k Kind) cookiesResult(ctx context.Context, cookies *browsers.Cookies) (signin.Result, error) {
	version, err := k.Ytdlp.Version(ctx)
	if err != nil {
		return signin.Result{}, fmt.Errorf("read browser cookies: %w", err)
	}

	login := youtubelogin.Login{Cookies: cookies, Channel: "", Google: false}

	return signedIn(&login, nil, describeYtdlp(version, nil)), nil
}

// signedIn returns what a sign-in found, with the login's details, the credentials, a name after
// YouTube, and a summary of the login and of the yt-dlp installed.
//
// Parameters:
//   - login: how the source signs in.
//   - fields: a Google account's OAuth client and refresh token, or nil.
//   - tool: describes yt-dlp, as describeYtdlp does.
//
// Returns:
//   - signin.Result: the result.
func signedIn(login *youtubelogin.Login, fields map[string]secrets.Secret, tool string) signin.Result {
	return signin.Result{
		Secrets: fields, Extra: login.Extra(), Name: name, URL: links.Home, User: login.Channel, Software: "",
		Summary: login.Summary() + summaryJoin + tool, Albums: signin.UnknownCount,
	}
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
