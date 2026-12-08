// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// Kind signs in to Jellyfin servers for the accounts manager and the source commands. It signs
// in with a password, which goes no further than the login, or through Quick Connect. The user
// approves a Quick Connect code in Jellyfin. Only the access token is kept.
type Kind struct {
	// Poll is how long a Quick Connect sign-in waits between its checks for approval.
	Poll time.Duration
	// FFmpeg reports whether ffmpeg is installed. When it is, the servers also send the formats
	// ffmpeg decodes as they are, such as ALAC and WavPack.
	FFmpeg bool
}

// quickConnect is a Quick Connect sign-in under way. Its first step starts the sign-in and hands
// out the code, and its second waits for the user to approve it.
type quickConnect struct {
	// client sends the calls.
	client *http.Client
	// started is the sign-in once its first step started it, or nil.
	started *api.QuickConnect
	// rawURL is the server address.
	rawURL string
	// deviceID is the device the token will be tied to.
	deviceID string
	// poll is how long the wait sleeps between checks.
	poll time.Duration
	// done reports whether the flow handed out its result.
	done bool
}

// name names Jellyfin servers: on the first run's button and in the add source menu, and as the
// name of a server added.
const name = "Jellyfin"

var (
	// Jellyfin servers are a kind of source the accounts manager signs in to.
	_ accounts.Kind = Kind{}
	// A Quick Connect sign-in is a flow of two steps.
	_ signin.Flow = (*quickConnect)(nil)
)

// Begin starts signing in to a Jellyfin server with method. A sign-in to a server again ties its
// token to the device the server's tokens are tied to. The server then keeps one device for gofi.
//
// Parameters:
//   - _: unused, since nothing is sent before the first step.
//   - method: [signin.MethodPassword] or [signin.MethodQuickConnect].
//   - in: the address, with the user and password for a password.
//   - existing: the server signed in to again, or nil for a new one.
//   - _: the secrets store, which the sign-in does not read.
//   - client: sends the calls.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], or the random source failure.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (k Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, existing *accounts.Account, _ secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	deviceID, err := device(existing)
	if err != nil {
		return nil, err
	}

	rawURL := in.Text[signin.FieldURL]

	switch method {
	case signin.MethodPassword:
		user, password := in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword]

		return signin.Once(func(ctx context.Context) (signin.Result, error) {
			login, err := api.LogIn(ctx, rawURL, deviceID, user, password, client)
			if err != nil {
				return signin.Result{}, err
			}

			return result(&login), nil
		}), nil
	case signin.MethodQuickConnect:
		return &quickConnect{
			client: client, started: nil, rawURL: rawURL, deviceID: deviceID, poll: k.Poll, done: false,
		}, nil
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}
}

// Check asks a Jellyfin server at the account's address about itself with the stored token,
// which checks the token. The call runs within the API timeout. The server is only checked,
// never played from. The formats it sends do not matter here.
//
// Parameters:
//   - ctx: bounds the call.
//   - acct: the account.
//   - stored: the stored credential fields.
//   - _: the secrets store, since the stored credentials need no renewal.
//   - client: sends the call.
//
// Returns:
//   - signin.Result: what the server reported, with the account's token and details.
//   - error: [accounts.ErrMissingDetails], a bad URL, or the call failure, such as
//     a refusal matching [signin.ErrRefused] for a token the server refuses.
func (Kind) Check(
	ctx context.Context, acct *accounts.Account, stored map[string]secrets.Secret, _ secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	server, err := newServer(acct, stored, client, api.StreamContainers)
	if err != nil {
		return signin.Result{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	info, err := server.client.Info(ctx)
	if err != nil {
		return signin.Result{}, fmt.Errorf("log in: %w", err)
	}

	return signin.Result{
		Secrets: stored, Extra: acct.Extra, Name: name, URL: acct.URL, User: acct.User,
		Software: accounts.KindJellyfin, Summary: summary(&info), Albums: signin.UnknownCount,
	}, nil
}

// CheckEdit refuses a new user that gives no password, since the server's token belongs to the
// user it signed in as.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - error: [accounts.ErrNewUserSignsIn], or nil.
func (Kind) CheckEdit(acct *accounts.Account, in *signin.Inputs) error {
	user, given := in.Text[signin.FieldUser]
	if given && user != "" && user != acct.User && !in.HasSecret() {
		return accounts.ErrNewUserSignsIn
	}

	return nil
}

// Connect builds a Jellyfin server from an account's token and details as [accounts.Serve] lists
// it. It does not contact the server. The server sends the formats gofi decodes itself as they
// are. With ffmpeg installed, it also sends the ones ffmpeg decodes as they are. It transcodes
// the rest to MP3.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store with the token.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the server's source. When it could not be built, the source fails
//     with [accounts.ErrMissingDetails], a bad URL or a token that is not in the store.
func (k Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	containers := api.StreamContainers
	if k.FFmpeg {
		containers = api.FFmpegContainers
	}

	build := func(stored map[string]secrets.Secret) (source.Server, error) {
		return newServer(acct, stored, client, containers)
	}

	return accounts.Serve(ctx, acct, k.Declaration().Label, playlistSorts(), creds, build)
}

// Declaration tells the frontends of Jellyfin servers: a server is named by the user, signs in
// with Quick Connect or a password, and keeps a token that belongs to the user it signed in as.
// An edit changes its address, or signs in again with a password or through Quick Connect.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k Kind) Declaration() accounts.Declaration {
	return accounts.Declaration{
		Name: accounts.KindJellyfin, Label: name, Home: "", DefaultName: "", Methods: k.Methods(),
		EditFields:    []string{signin.FieldURL, signin.FieldUser, signin.FieldPassword, signin.MethodQuickConnect},
		StoreOnSignIn: false, RenewsOnCheck: false, Renames: false, UserSignsIn: true, Relink: false,
		PlaysVideos: false, UserPosted: false,
	}
}

// Keeps reports that every sign-in keeps credentials in the secrets store.
//
// Parameters:
//   - _: the sign-in method.
//
// Returns:
//   - bool: true.
func (Kind) Keeps(string) bool {
	return true
}

// MethodOf tells no methods of a Jellyfin account apart, since both keep the same token.
//
// Returns:
//   - string: "".
func (Kind) MethodOf(*accounts.Account) string {
	return ""
}

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: a password, then a Quick Connect code.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: signin.MethodPassword, Label: "Password", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false,
				EditRequired: true, Kept: false,
			},
			{Name: signin.FieldUser, Label: "User", Secret: false, Optional: false, EditRequired: true, Kept: false},
			{
				Name: signin.FieldPassword, Label: "Password", Secret: true, Optional: false,
				EditRequired: false, Kept: true,
			},
		}},
		{Name: signin.MethodQuickConnect, Label: "Quick Connect", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false,
				EditRequired: true, Kept: false,
			},
		}},
	}
}

// PlanEdit plans an edit of a Jellyfin server. A new password signs in again as a password does.
// An edit that asks to sign in again and gives no password signs in through Quick Connect. Any
// other edit keeps the token, at the address the edit gives.
//
// Parameters:
//   - _: the account, whose methods keep the same token.
//   - in: what the edit gives, and whether the user asks it to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (Kind) PlanEdit(_ *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	plan := accounts.EditPlan{SignIn: "", Method: signin.MethodPassword, Forget: nil}
	if in.SignInAgain && !in.HasSecret() {
		plan.SignIn = signin.MethodQuickConnect
	}

	return plan, nil
}

// Ready reports a Jellyfin server ready to add, since it needs nothing of this computer.
//
// Returns:
//   - error: nil.
func (Kind) Ready(context.Context) error {
	return nil
}

// Revise returns the account at the address and as the user the edit gives, as
// [accounts.Readdress] works it out.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - accounts.Account: the account after the edit.
//   - error: [accounts.ErrBadURL] or an error for an address that holds credentials.
func (Kind) Revise(acct *accounts.Account, in *signin.Inputs) (accounts.Account, error) {
	return accounts.Readdress(acct, in) //nolint:wrapcheck // accounts errors already say what failed.
}

// Summary describes a Jellyfin server by its user and address.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: as [accounts.Account.Summary] words it.
//   - error: nil.
func (Kind) Summary(acct *accounts.Account) (string, error) {
	return acct.Summary(), nil
}

// Close drops the code, which the server forgets on its own.
//
// Returns:
//   - error: nil.
func (q *quickConnect) Close() error {
	q.started = nil

	return nil
}

// Next takes the sign-in's next step. The first step starts the sign-in and hands out the code
// to approve. The second waits for the approval and checks once every poll.
//
// Parameters:
//   - ctx: bounds the start or the wait. The wait stops when ctx ends.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code, then [signin.Done] with what the sign-in found.
//   - error: a bad URL, an error for a server with quick connect off, the cancellation of
//     ctx, the call failure, or [signin.ErrFlowDone] once the result was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (q *quickConnect) Next(ctx context.Context) (signin.Step, error) {
	switch {
	case q.done:
		return nil, signin.ErrFlowDone
	case q.started == nil:
		started, err := api.StartQuickConnect(ctx, q.rawURL, q.deviceID, q.client)
		if err != nil {
			return nil, err
		}

		q.started = started

		return signin.Prompt{Listening: nil, Paste: nil, Code: started.Code(), URL: "", Redirect: "", Expires: 0}, nil
	default:
		login, err := q.started.Wait(ctx, q.poll)
		if err != nil {
			return nil, err
		}

		q.done = true

		return signin.Done{Result: result(&login)}, nil
	}
}

// device returns the device a sign-in ties its token to: the one the existing server's tokens are
// tied to, or a new one for a new server or one that records none.
//
// Parameters:
//   - existing: the server signed in to again, or nil.
//
// Returns:
//   - string: the device ID.
//   - error: the random source failure.
func device(existing *accounts.Account) (string, error) {
	if existing != nil && existing.Extra[extraDevice] != "" {
		return existing.Extra[extraDevice], nil
	}

	return accounts.NewDeviceID() //nolint:wrapcheck // accounts errors already say what failed.
}

// result returns what a login found, to store and to show. It holds the access token, the user,
// the device and a summary such as Jellyfin 10.10.3. It never holds a password.
//
// Parameters:
//   - login: the login.
//
// Returns:
//   - signin.Result: the result.
func result(login *api.Login) signin.Result {
	return signin.Result{
		Secrets: map[string]secrets.Secret{fieldToken: login.Auth.Token},
		Extra:   map[string]string{extraUser: login.Auth.UserID, extraDevice: login.DeviceID},
		Name:    name, URL: login.URL, User: login.Auth.UserName, Software: accounts.KindJellyfin,
		Summary: summary(&login.Info), Albums: signin.UnknownCount,
	}
}

// summary names a server's software and version, such as Jellyfin 10.10.3.
//
// Parameters:
//   - info: what the server reported.
//
// Returns:
//   - string: the summary, or Jellyfin alone when the server reports no version.
func summary(info *api.Info) string {
	return strings.TrimSpace(name + " " + info.Version)
}
