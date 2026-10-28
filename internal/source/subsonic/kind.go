// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// Kind signs in to Subsonic servers, such as Navidrome, for the accounts manager and the source
// commands.
type Kind struct{}

// The sign-in methods of a Subsonic server.
const (
	// MethodPassword signs in with the address, the user and the password, which becomes a
	// salted token and goes no further.
	MethodPassword = "password"
	// MethodAPIKey signs in with the address and an API key, as OpenSubsonic servers take.
	MethodAPIKey = "api-key"
	// FieldAPIKey is the API key, a secret, which [MethodAPIKey] takes and the secrets store keeps.
	FieldAPIKey = "apikey"
)

var (
	// ErrNoUser is returned for a Subsonic password with no user name. It matches
	// [signin.ErrNoUser].
	ErrNoUser = signin.Failure("a user name is needed with a password", signin.ErrNoUser)
	// ErrKeyHasNoUser is returned for a user name given to a Subsonic source that logs in with an
	// API key, which sends no user. It matches [signin.ErrUserNotTaken].
	ErrKeyHasNoUser = signin.Failure(
		"a source that logs in with an API key has no user name (give a password)", signin.ErrUserNotTaken,
	)
)

// Subsonic servers are a kind of source the accounts manager signs in to.
var _ accounts.Kind = Kind{}

// Begin starts signing in to a Subsonic server with method. The sign-in is one login, which the
// flow's only step makes, and its result names the account after the software the server runs.
//
// Parameters:
//   - _: unused, since nothing happens before the step.
//   - method: [MethodPassword] or [MethodAPIKey].
//   - in: the address, and the user and password, or the API key.
//   - _: the server signed in to again, which a login does not need.
//   - _: the secrets store, which the sign-in does not read.
//   - client: sends the login.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], [ErrNoUser], or a password that makes no token.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, _ *accounts.Account, _ secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	var auth Auth

	switch method {
	case MethodPassword:
		user := in.Text[signin.FieldUser]
		if user == "" {
			return nil, ErrNoUser
		}

		var err error

		auth, err = TokenAuth(user, in.Secrets[signin.FieldPassword])
		if err != nil {
			return nil, fmt.Errorf("log in: %w", err)
		}
	case MethodAPIKey:
		auth = APIKeyAuth(in.Secrets[FieldAPIKey])
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	rawURL := in.Text[signin.FieldURL]

	return signin.Once(func(ctx context.Context) (signin.Result, error) {
		login, err := LogIn(ctx, rawURL, auth, client)
		if err != nil {
			return signin.Result{}, err
		}

		return result(rawURL, &auth, &login), nil
	}), nil
}

// Check logs in to a Subsonic server at the account's address with its stored salted token, as
// its user, or with its stored API key, which takes no user.
//
// Parameters:
//   - ctx: bounds the login.
//   - acct: the account.
//   - stored: the stored credential fields.
//   - _: the secrets store, since the stored credentials need no renewal.
//   - client: sends the login.
//
// Returns:
//   - signin.Result: what the login found.
//   - error: [ErrNoCredentials], [ErrKeyHasNoUser] for an API key with a user, or a [LogIn]
//     failure such as [ErrBadCredentials].
func (Kind) Check(
	ctx context.Context, acct *accounts.Account, stored map[string]secrets.Secret, _ secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	auth, err := AuthFromFields(acct.User, stored)
	if err != nil {
		return signin.Result{}, fmt.Errorf("%s: %w", acct.Name, err)
	}

	if !auth.APIKey.Empty() && acct.User != "" {
		return signin.Result{}, ErrKeyHasNoUser
	}

	login, err := LogIn(ctx, acct.URL, auth, client)
	if err != nil {
		return signin.Result{}, err
	}

	return result(acct.URL, &auth, &login), nil
}

// Connect builds a Subsonic server from an account's stored credentials, without contacting it, as
// [accounts.Serve] lists it.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store with the credentials.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the server's source, failing with missing credentials or a bad URL when it could not be built.
func (Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	return accounts.Serve(ctx, acct, creds, func(stored map[string]secrets.Secret) (source.Server, error) {
		return newServer(acct, stored, client)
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
//   - []signin.Method: a password, then an API key.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: MethodPassword, Label: "Password", Fields: []signin.Field{
			{Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false},
			{Name: signin.FieldUser, Label: "User", Secret: false, Optional: false},
			{Name: signin.FieldPassword, Label: "Password", Secret: true, Optional: false},
		}},
		{Name: MethodAPIKey, Label: "API key", Fields: []signin.Field{
			{Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false},
			{Name: FieldAPIKey, Label: "API key", Secret: true, Optional: false},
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
