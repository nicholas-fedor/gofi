// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Kind signs in to SoundCloud accounts with the user's own app for the accounts manager and the
// source commands. It builds their sources, which keep playlists alone. Each source is built once,
// so one session spends the account's refresh tokens.
type Kind struct {
	// Listen is the loopback address a new sign-in listens on for the browser, such as
	// [auth.ListenAddress].
	Listen string
	// Base is the base URL of a server with SoundCloud's paths, such as the end-to-end tests' fake,
	// or "" for SoundCloud.
	Base string
}

// linkFlow is a SoundCloud sign-in under way. Its first step starts it, listens for the browser,
// and hands out the page to open. Its second step waits for the browser or a pasted address.
type linkFlow struct {
	// start starts the sign-in.
	start func(ctx context.Context) (*appSignIn, error)
	// link is the sign-in once its first step started it, or nil.
	link *appSignIn
	// done reports whether the flow handed out its result.
	done bool
}

// What a SoundCloud source records, and its name.
const (
	// host is the host name the sidebar shows for a SoundCloud source.
	host = "soundcloud.com"
	// extraRedirect is the detail that records the redirect address the account signed in with,
	// which every grant sends again.
	extraRedirect = "redirect"
	// home is the address the account records.
	home = "https://soundcloud.com"
	// name is the name a source gets when the user names none.
	name = "SoundCloud"
)

var (
	// SoundCloud accounts are a kind of source the accounts manager signs in to.
	_ accounts.Kind = Kind{}
	// A SoundCloud sign-in is a flow of two steps.
	_ signin.Flow = (*linkFlow)(nil)
)

// Begin starts a SoundCloud sign-in with the app in gives. A source signed in to again with no app
// given uses the app the source keeps, and listens on the address its redirect names.
//
// Parameters:
//   - method: [signin.MethodApp].
//   - in: the app's client ID and client secret, or none for a source signed in to again.
//   - existing: the source signed in to again, or nil for a new one.
//   - creds: the secrets store with the existing source's app, or nil for a new one.
//   - client: sends the calls.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod].
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, existing *accounts.Account, creds secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	if method != signin.MethodApp {
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	id, secret := in.Secrets[signin.FieldClientID], in.Secrets[signin.FieldClientSecret]
	start := func(ctx context.Context) (*appSignIn, error) {
		return startAt(ctx, client, k.Base, id, secret, k.Listen)
	}

	if existing != nil && id.Empty() && secret.Empty() {
		start = func(ctx context.Context) (*appSignIn, error) {
			return startAgain(ctx, client, k.Base, creds, existing)
		}
	}

	return &linkFlow{start: start, link: nil, done: false}, nil
}

// Check signs in to a SoundCloud account with its stored sign-in and sums up what it lists. A
// refresh token SoundCloud renews on the way goes to the secrets store.
//
// Parameters:
//   - ctx: bounds the calls.
//   - acct: the account.
//   - creds: the secrets store with the sign-in.
//   - client: sends the calls.
//
// Returns:
//   - signin.Result: the summary, such as the username and how many playlists it lists.
//   - error: the sign-in's failure, which matches [source.ErrSignIn] when signing in again fixes
//     it.
func (k Kind) Check(
	ctx context.Context, acct *accounts.Account, _ map[string]secrets.Secret, creds secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	src, err := connect(ctx, creds, acct, client, k.Base)
	if err != nil {
		return signin.Result{}, err
	}

	summary, err := src.summary(ctx)
	if err != nil {
		return signin.Result{}, err
	}

	return signin.Result{
		Secrets: nil, Extra: acct.Extra, Name: name, URL: acct.URL, User: acct.User, Software: "",
		Summary: summary.String(), Albums: signin.UnknownCount,
	}, nil
}

// CheckEdit takes every edit of a SoundCloud source, which renames it or signs it in again.
//
// Returns:
//   - error: nil.
func (Kind) CheckEdit(*accounts.Account, *signin.Inputs) error {
	return nil
}

// Connect builds the source of a SoundCloud account from its stored sign-in, without contacting
// SoundCloud.
//
// The source keeps playlists alone and lists them in the order they were added, and it searches and
// fetches covers. It tells how much of each track SoundCloud lets gofi play. Each listing is kept for
// ten minutes, or until the source's Refresh.
//
// A source that could not be built fails every listing and search with the reason, which its status
// gives too, or the status for signing in again when the sign-in is missing from the store. A
// source named "soundcloud" shows as SoundCloud.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store, which also keeps the refresh tokens renewals give.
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
		PlaylistSorts: playlistSorts(), Key: acct.Key(), Revision: acct.Revision, Since: acct.Since,
		Name: acct.DisplayName(label), Kind: acct.Kind,
		Paging: catalog.Paging{Rows: 0, Local: false},
		Label:  label, Host: host,
		Status: source.StatusUnchecked, InSearch: acct.InSearch, PlaylistsOnly: true,
	}

	src, err := connect(ctx, creds, acct, client, k.Base)
	if err != nil {
		down := source.Unreachable{Err: err}

		conn.Err, conn.Status = err, source.StatusOf(err)
		conn.Browser, conn.Lists, conn.Searcher = down, down, down

		return conn
	}

	conn.Browser, conn.Lists, conn.Searcher, conn.Art, conn.Avail = src, src, src, src, src
	conn.Refresh = src.lists.Forget
	conn.Check = func(ctx context.Context) error {
		_, err := src.summary(ctx)

		return err
	}
	conn.Test = func(ctx context.Context) (source.Tested, error) {
		summary, err := src.summary(ctx)
		if err != nil {
			return source.Tested{Limits: nil, User: "", Playlists: 0, Counted: false}, err
		}

		return source.Tested{Limits: nil, User: summary.User, Playlists: summary.Playlists, Counted: true}, nil
	}
	conn.Player = source.Player{Open: src, Seek: src, Warm: nil, Report: nil, Live: false}

	return cache.Wrap(&conn, cache.DefaultTTL, cache.DefaultRows)
}

// Declaration tells the frontends of SoundCloud sources.
//
// A source is called SoundCloud unless the user names it, and signs in with the user's own app. A
// check renews the sign-in, which spends the refresh token. An edit renames the source, or signs it
// in again with the app it keeps.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k Kind) Declaration() accounts.Declaration {
	return accounts.Declaration{
		Name: accounts.KindSoundCloud, Label: name, Home: home,
		DefaultName: name, Methods: k.Methods(), EditFields: []string{signin.MethodApp},
		StoreOnSignIn: false, RenewsOnCheck: true, Renames: true, UserSignsIn: false, Relink: false,
		PlaysVideos: false, UserPosted: true,
	}
}

// Keeps reports that every sign-in keeps credentials in the secrets store.
//
// Returns:
//   - bool: true.
func (Kind) Keeps(string) bool {
	return true
}

// MethodOf tells no methods of a SoundCloud account apart, since it has one.
//
// Returns:
//   - string: "".
func (Kind) MethodOf(*accounts.Account) string {
	return ""
}

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: the user's own app.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{
			Name: signin.MethodApp, Label: "Your SoundCloud app", Page: "", Redirect: auth.RedirectURI,
			Fields: []signin.Field{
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

// PlanEdit plans an edit of a SoundCloud source. An edit that asks to sign in again signs in with
// the user's app, the one the source keeps unless the edit gives another, and any other renames it
// alone.
//
// Parameters:
//   - in: what the edit gives, and whether the user asks it to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (Kind) PlanEdit(_ *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	plan := accounts.EditPlan{SignIn: "", Method: "", Forget: nil}
	if in.SignInAgain {
		plan.SignIn = signin.MethodApp
	}

	return plan, nil
}

// Revise returns the account as it is, since an edit of a SoundCloud source changes its name alone.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - accounts.Account: the account.
//   - error: nil.
func (Kind) Revise(acct *accounts.Account, _ *signin.Inputs) (accounts.Account, error) {
	return *acct, nil
}

// SameLibrary reports that every SoundCloud account gives the same library, since a track has the same ID for each
// user and gofi sends no plays or favorites to the service.
//
// Returns:
//   - bool: true.
func (Kind) SameLibrary(_, _ *accounts.Account) bool {
	return true
}

// Summary describes a SoundCloud source by its user.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: such as SoundCloud · nick.
//   - error: nil.
func (Kind) Summary(acct *accounts.Account) (string, error) {
	return name + " · " + acct.User, nil
}

// Close stops listening for the browser and drops the refresh token, which only the sign-in holds
// until a source keeps it.
//
// Returns:
//   - error: nil.
func (f *linkFlow) Close() error {
	if f.link != nil {
		// The secrets store keeps the refresh token once a source keeps the sign-in.
		f.link.keeper.Drop()

		_ = f.link.Close()
	}

	return nil
}

// Next takes the sign-in's next step.
//
// The first step starts the sign-in and hands out the page to open, with the paste that may approve
// it, and how long the listener waits for the browser. The second step waits for the browser or a
// paste. Then it hands out the app, the refresh token, and the username.
//
// Parameters:
//   - ctx: bounds the start, or the wait.
//
// Returns:
//   - signin.Step: [signin.Prompt] and then [signin.Done].
//   - error: a refusal of an empty client ID or secret, the secrets failure of a stored app, the
//     wait's or the trade's failure, or [signin.ErrFlowDone] once the result was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *linkFlow) Next(ctx context.Context) (signin.Step, error) {
	switch {
	case f.done:
		return nil, signin.ErrFlowDone
	case f.link == nil:
		link, err := f.start(ctx)
		if err != nil {
			return nil, err
		}

		f.link = link

		return signin.Prompt{
			Listening: link.listening(), Paste: link.paste, Code: "", URL: link.pageURL(),
			Redirect: link.redirectAddress(), Expires: auth.WaitTimeout,
		}, nil
	default:
		err := f.link.wait(ctx)
		if err != nil {
			return nil, err
		}

		values, user, err := f.link.credentials(ctx)
		if err != nil {
			return nil, err
		}

		f.done = true

		return signin.Done{Result: signin.Result{
			Secrets: values, Extra: map[string]string{extraRedirect: f.link.redirectAddress()},
			Name: name, URL: home, User: user, Software: "",
			Summary: name + " · " + user, Albums: signin.UnknownCount,
		}}, nil
	}
}
