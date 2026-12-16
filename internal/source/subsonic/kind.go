// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// Kind signs in to Subsonic servers, such as Navidrome, for the accounts manager and the source
// commands.
type Kind struct {
	// Articles returns the articles names sort without, or is nil for the default list.
	Articles func() catalog.Articles
}

// The names of a Subsonic server that does not report its software.
const (
	// fallbackName is the source name of a Subsonic server that does not report its software.
	fallbackName = "Subsonic"
	// apiCopy is the label of a server that does not report its software. Its API version follows.
	apiCopy = "Subsonic API "
)

var (
	// errNoUser is returned for a Subsonic password with no user name. It matches
	// [signin.ErrNoUser].
	errNoUser = signin.Failure("a user name is needed with a password", signin.ErrNoUser)
	// errKeyHasNoUser is returned for a user name given to a Subsonic source that logs in with an
	// API key, which sends no user. It matches [signin.ErrUserNotTaken].
	errKeyHasNoUser = signin.Failure(
		"a source that logs in with an API key has no user name (give a password)", signin.ErrUserNotTaken,
	)
)

// Subsonic servers are a kind of source the accounts manager signs in to.
var _ accounts.Kind = Kind{}

// Begin starts signing in to a Subsonic server with method. The sign-in is one login, which the
// flow's only step makes. Its result gives the account the name of the software the server runs.
//
// Parameters:
//   - _: unused, since nothing happens before the step.
//   - method: [signin.MethodPassword] or [signin.MethodAPIKey].
//   - in: the address, with the user and password or the API key.
//   - _: the server signed in to again, which a login does not need.
//   - _: the secrets store, which the sign-in does not read.
//   - client: sends the login.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], an error matching [signin.ErrNoUser] for a password with no
//     user name, or the failure of a password that makes no token.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (Kind) Begin(
	_ context.Context, method string, in *signin.Inputs, _ *accounts.Account, _ secrets.Store,
	client *http.Client,
) (signin.Flow, error) {
	var auth api.Auth

	switch method {
	case signin.MethodPassword:
		user := in.Text[signin.FieldUser]
		if user == "" {
			return nil, errNoUser
		}

		var err error

		auth, err = api.TokenAuth(user, in.Secrets[signin.FieldPassword])
		if err != nil {
			return nil, fmt.Errorf("log in: %w", err)
		}
	case signin.MethodAPIKey:
		auth = api.APIKeyAuth(in.Secrets[signin.FieldAPIKey])
	default:
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	rawURL := in.Text[signin.FieldURL]

	return signin.Once(func(ctx context.Context) (signin.Result, error) {
		login, err := api.LogIn(ctx, rawURL, auth, client)
		if err != nil {
			return signin.Result{}, err
		}

		return result(rawURL, &auth, &login), nil
	}), nil
}

// Check logs in to a Subsonic server at the account's address. It logs in as the account's user
// with its stored salted token, or with its stored API key, which takes no user.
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
//   - error: an error for an account with no credentials, a refusal for an API key with a
//     user, or a [api.LogIn] failure such as a refusal matching [signin.ErrRefused].
func (Kind) Check(
	ctx context.Context, acct *accounts.Account, stored map[string]secrets.Secret, _ secrets.Store,
	client *http.Client,
) (signin.Result, error) {
	auth, err := api.AuthFromFields(acct.User, stored)
	if err != nil {
		return signin.Result{}, fmt.Errorf("%s: %w", acct.Name, err)
	}

	if !auth.APIKey.Empty() && acct.User != "" {
		return signin.Result{}, errKeyHasNoUser
	}

	login, err := api.LogIn(ctx, acct.URL, auth, client)
	if err != nil {
		return signin.Result{}, err
	}

	return result(acct.URL, &auth, &login), nil
}

// CheckEdit takes every edit of a Subsonic server, whose address and user are signed in at with
// the stored credentials before the edit is recorded.
//
// Returns:
//   - error: nil.
func (Kind) CheckEdit(*accounts.Account, *signin.Inputs) error {
	return nil
}

// Connect builds a Subsonic server from an account's stored credentials as [accounts.Serve]
// lists it. It does not contact the server.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store with the credentials.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the server's source. When it could not be built, the source fails
//     with missing credentials or a bad URL.
func (k Kind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	build := func(stored map[string]secrets.Secret) (source.Server, error) {
		srv, err := newServer(acct, stored, client)
		if err != nil {
			return nil, err
		}

		if k.Articles != nil {
			srv.articles = k.Articles
		}

		return srv, nil
	}

	return accounts.Serve(ctx, acct, k.Declaration().Label, playlistSorts(), creds, build)
}

// Declaration tells the frontends of Subsonic servers: a server is named by the user, signs in
// with a password or an API key, and an edit changes its address, its user or its password.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k Kind) Declaration() accounts.Declaration {
	return accounts.Declaration{
		Name: accounts.KindSubsonic, Label: fallbackName, Home: "", DefaultName: "", Methods: k.Methods(),
		EditFields:    []string{signin.FieldURL, signin.FieldUser, signin.FieldPassword},
		StoreOnSignIn: false, RenewsOnCheck: false, Renames: false, UserSignsIn: false, Relink: false,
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

// MethodOf returns the method a Subsonic account signs in with, from the credential fields the
// database records of it.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: [signin.MethodAPIKey] for an account that keeps an API key, and
//     [signin.MethodPassword] for any other.
func (Kind) MethodOf(acct *accounts.Account) string {
	if slices.Contains(acct.Fields, signin.FieldAPIKey) {
		return signin.MethodAPIKey
	}

	return signin.MethodPassword
}

// Methods returns the kind's sign-in methods, each with the fields Begin reads for it.
//
// Returns:
//   - []signin.Method: a password, then an API key.
func (Kind) Methods() []signin.Method {
	return []signin.Method{
		{Name: signin.MethodPassword, Label: "Password", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false,
				EditRequired: true, Kept: false,
			},
			{Name: signin.FieldUser, Label: "User", Secret: false, Optional: false, EditRequired: false, Kept: false},
			{
				Name: signin.FieldPassword, Label: "Password", Secret: true, Optional: false,
				EditRequired: false, Kept: true,
			},
		}},
		{Name: signin.MethodAPIKey, Label: "API key", Page: "", Redirect: "", Fields: []signin.Field{
			{
				Name: signin.FieldURL, Label: "Server address", Secret: false, Optional: false,
				EditRequired: true, Kept: false,
			},
			{
				Name: signin.FieldAPIKey, Label: "API key", Secret: true, Optional: false,
				EditRequired: false, Kept: true,
			},
		}},
	}
}

// PlanEdit plans an edit of a Subsonic server. A new password signs in again as a password does.
// Any other edit keeps the method the server signs in with.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - accounts.EditPlan: the plan, which signs in through no flow.
//   - error: nil.
func (k Kind) PlanEdit(acct *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	method := k.MethodOf(acct)
	if password, ok := in.Secrets[signin.FieldPassword]; ok && !password.Empty() {
		method = signin.MethodPassword
	}

	return accounts.EditPlan{SignIn: "", Method: method, Forget: nil}, nil
}

// Ready reports a Subsonic server ready to add, since it needs nothing of this computer.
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

// Summary describes a Subsonic server by its user and address.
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

// result returns what a login found, to store and to show. It has the account's credential
// fields, never the password they came from. It gives the account the name of the server's
// software and adds a summary such as Navidrome 0.58.
//
// Parameters:
//   - rawURL: the server's address.
//   - auth: the credentials that logged in.
//   - login: what the server reported.
//
// Returns:
//   - signin.Result: the result.
func result(rawURL string, auth *api.Auth, login *api.Login) signin.Result {
	return signin.Result{
		Secrets: auth.Fields(), Extra: nil, Name: serverName(login.Software.Type, fallbackName), URL: rawURL,
		User: auth.User, Software: login.Software.Type, Summary: softwareLabel(&login.Software), Albums: login.Albums,
	}
}

// softwareLabel names a server's software and version, such as Navidrome 0.58.
//
// Parameters:
//   - software: what the server reported.
//
// Returns:
//   - string: the label, or Subsonic API and its version when the server does not report its
//     software.
func softwareLabel(software *api.Software) string {
	if software.Type == "" {
		return apiCopy + software.API
	}

	first, size := utf8.DecodeRuneInString(software.Type)
	label := string(unicode.ToUpper(first)) + software.Type[size:]

	return strings.TrimSpace(label + " " + software.Version)
}

// serverName returns the source name for a server that reports its software. It is the
// software's name with its first letter in capitals, such as Navidrome. It keeps only the
// letters and digits and the dot, dash and underscore characters a source name allows. When
// nothing of the name is left, it returns the fallback name.
//
// Parameters:
//   - software: the software the server reports, such as "navidrome", or "".
//   - fallback: the name when the software gives none, such as Subsonic.
//
// Returns:
//   - string: the name, which [accounts.CheckName] accepts.
func serverName(software, fallback string) string {
	kept := strings.Map(func(char rune) rune {
		switch {
		case char < unicode.MaxASCII && (unicode.IsLetter(char) || unicode.IsDigit(char)):
			return char
		case char == '.', char == '-', char == '_':
			return char
		case unicode.IsSpace(char):
			return '-'
		default:
			return -1
		}
	}, strings.TrimSpace(software))

	kept = strings.TrimLeft(kept, ".-_")
	if kept == "" || accounts.CheckName(kept) != nil {
		return fallback
	}

	return strings.ToUpper(kept[:1]) + kept[1:]
}
