// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// Kind signs in to Jellyfin servers for the accounts manager and the source commands: with a
// password, which goes no further than the login, or through Quick Connect, whose code the user
// approves in Jellyfin. Only the access token is kept.
type Kind struct {
	// Poll is how long a Quick Connect sign-in waits between its checks for approval.
	Poll time.Duration
	// FFmpeg reports whether ffmpeg is installed, so the servers also send the formats ffmpeg
	// decodes as they are, such as ALAC and WavPack.
	FFmpeg bool
}

// quickConnect is a Quick Connect sign-in under way. Its first step starts the sign-in and hands
// out the code, and its second waits for the user to approve it.
type quickConnect struct {
	// client sends the calls.
	client *http.Client
	// started is the sign-in once its first step started it, or nil.
	started *QuickConnect
	// rawURL is the server address.
	rawURL string
	// deviceID is the device the token will be tied to.
	deviceID string
	// poll is how long the wait sleeps between checks.
	poll time.Duration
	// done reports whether the flow handed out its result.
	done bool
}

// The sign-in methods of a Jellyfin server, and the name of one.
const (
	// MethodPassword signs in with the address, the user and the password.
	MethodPassword = "password"
	// MethodQuickConnect signs in with the address and a code the user approves in Jellyfin.
	MethodQuickConnect = "quick-connect"
	// Name names Jellyfin servers: on the first run's button and in the add source menu, and as
	// the name of a server added.
	Name = "Jellyfin"
)

var (
	// Jellyfin servers are a kind of source the accounts manager signs in to.
	_ accounts.Kind = Kind{}
	// A Quick Connect sign-in is a flow of two steps.
	_ signin.Flow = (*quickConnect)(nil)
)

// Begin starts signing in to a Jellyfin server with method. A sign-in to a server again ties its
// token to the device the server's tokens are tied to, so the server keeps one device for gofi.
//
// Parameters:
//   - _: unused, since nothing is sent before the first step.
//   - method: [MethodPassword] or [MethodQuickConnect].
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
	case MethodPassword:
		user, password := in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword]

		return signin.Once(func(ctx context.Context) (signin.Result, error) {
			login, err := LogIn(ctx, rawURL, deviceID, user, password, client)
			if err != nil {
				return signin.Result{}, err
			}

			return result(&login), nil
		}), nil
	case MethodQuickConnect:
		return &quickConnect{
			client: client, started: nil, rawURL: rawURL, deviceID: deviceID, poll: k.Poll, done: false,
		}, nil
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}
}

// Check asks a Jellyfin server at the account's address about itself with the stored token,
// within the API timeout, which checks the token. The server is only checked, never played
// from, so the formats it sends do not matter.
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
//     [ErrBadCredentials] for a token the server refuses.
func (Kind) Check(
	ctx context.Context, acct *accounts.Account, stored map[string]secrets.Secret, _ secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	server, err := newServer(acct, stored, client, streamContainers)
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
		Secrets: stored, Extra: acct.Extra, Name: Name, URL: acct.URL, User: acct.User,
		Software: accounts.KindJellyfin, Summary: summary(&info), Albums: signin.UnknownCount,
	}, nil
}

// Connect builds a Jellyfin server from an account's token and details, without contacting it,
// as [accounts.Serve] lists it. The server sends the formats gofi decodes itself as they are, and
// with ffmpeg installed also the ones ffmpeg decodes, and transcodes the rest to MP3.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store with the token.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the server's source, failing with [accounts.ErrMissingDetails], a bad
//     URL or a token the store does not hold when it could not be built.
func (k Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	containers := streamContainers
	if k.FFmpeg {
		containers = ffmpegContainers
	}

	return accounts.Serve(ctx, acct, creds, func(stored map[string]secrets.Secret) (source.Server, error) {
		return newServer(acct, stored, client, containers)
	})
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

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: a password, then a Quick Connect code.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: MethodPassword, Label: "Password", Fields: []signin.Field{
			{Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false},
			{Name: signin.FieldUser, Label: "User", Secret: false, Optional: false},
			{Name: signin.FieldPassword, Label: "Password", Secret: true, Optional: false},
		}},
		{Name: MethodQuickConnect, Label: "Quick Connect", Fields: []signin.Field{
			{Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false},
		}},
	}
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
//   - error: [accounts.ErrBadURL] or [accounts.ErrURLSecrets].
func (Kind) Revise(acct *accounts.Account, in *signin.Inputs) (accounts.Account, error) {
	return accounts.Readdress(acct, in) //nolint:wrapcheck // accounts errors already say what failed.
}

// Close drops the code, which the server forgets on its own.
//
// Returns:
//   - error: nil.
func (q *quickConnect) Close() error {
	q.started = nil

	return nil
}

// Next takes the sign-in's next step: the first starts it and hands out the code to approve, and
// the second waits for the approval, checking once every poll.
//
// Parameters:
//   - ctx: bounds the start, or the wait, which stops when it ends.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code, then [signin.Done] with what the sign-in found.
//   - error: [ErrBadURL], [ErrQuickConnectOff], the cancellation of ctx, the call failure, or
//     [signin.ErrFlowDone] once the result was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (q *quickConnect) Next(ctx context.Context) (signin.Step, error) {
	switch {
	case q.done:
		return nil, signin.ErrFlowDone
	case q.started == nil:
		started, err := StartQuickConnect(ctx, q.rawURL, q.deviceID, q.client)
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
	if existing != nil && existing.Extra[ExtraDevice] != "" {
		return existing.Extra[ExtraDevice], nil
	}

	return accounts.NewDeviceID() //nolint:wrapcheck // accounts errors already say what failed.
}

// result returns what a login found, to store and to show: the access token, never a password,
// the user and the device, and a summary such as Jellyfin 10.10.3.
//
// Parameters:
//   - login: the login.
//
// Returns:
//   - signin.Result: the result.
func result(login *Login) signin.Result {
	return signin.Result{
		Secrets: map[string]secrets.Secret{FieldToken: login.Auth.Token},
		Extra:   map[string]string{ExtraUser: login.Auth.UserID, ExtraDevice: login.DeviceID},
		Name:    Name, URL: login.URL, User: login.Auth.UserName, Software: accounts.KindJellyfin,
		Summary: summary(&login.Info), Albums: signin.UnknownCount,
	}
}

// summary names a server's software and version, such as Jellyfin 10.10.3.
//
// Parameters:
//   - info: what the server reported.
//
// Returns:
//   - string: the summary, or Jellyfin alone when the server names no version.
func summary(info *Info) string {
	return strings.TrimSpace(Name + " " + info.Version)
}
