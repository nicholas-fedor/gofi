// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/signin"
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
	// apiCopy names a server that does not name its software, before its API version.
	apiCopy = "Subsonic API "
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
//   - client: sends the login.
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], or a password that makes no token.
//
//nolint:ireturn // A kind hands out the flow of its sign-in.
func (Kind) Begin(_ context.Context, method string, in *signin.Inputs, client *http.Client) (signin.Flow, error) {
	var auth Auth

	switch method {
	case MethodPassword:
		var err error

		auth, err = TokenAuth(in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword])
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

// result returns what a login found, to store and to show: the account's credential fields,
// never the password they came from, its name after the server's software, and a summary such as
// Navidrome 0.58.
//
// Parameters:
//   - rawURL: the server's address.
//   - auth: the credentials that logged in.
//   - login: what the server reported.
//
// Returns:
//   - signin.Result: the result.
func result(rawURL string, auth *Auth, login *Login) signin.Result {
	return signin.Result{
		Secrets: auth.Fields(), Extra: nil, Name: serverName(login.Software.Type, Name), URL: rawURL, User: auth.User,
		Software: login.Software.Type, Summary: softwareLabel(&login.Software), Albums: login.Albums,
	}
}

// softwareLabel names a server's software and version, such as Navidrome 0.58.
//
// Parameters:
//   - software: what the server reported.
//
// Returns:
//   - string: the label, or Subsonic API and its version when the server does not name its
//     software.
func softwareLabel(software *Software) string {
	if software.Type == "" {
		return apiCopy + software.API
	}

	first, size := utf8.DecodeRuneInString(software.Type)
	label := string(unicode.ToUpper(first)) + software.Type[size:]

	return strings.TrimSpace(label + " " + software.Version)
}
