// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Login is what a Subsonic server that accepted a login reports.
type Login struct {
	// Software is what the server says about itself.
	Software Software
	// Albums is how many albums the server holds, or [TotalUnknown] when it does not
	// say.
	Albums int
}

// LogIn logs in to a Subsonic server and reads what it says about itself and how many
// albums it holds. It stores nothing, so the add flows can test a login before adding the
// server.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - rawURL: the server address.
//   - auth: the credentials, a salted token or an API key.
//   - client: the HTTP client.
//
// Returns:
//   - Login: what the server reports.
//   - error: [ErrBadURL], a login failure such as [ErrBadCredentials], or the
//     call failure.
func LogIn(ctx context.Context, rawURL string, auth Auth, client *http.Client) (Login, error) {
	server, err := New(rawURL, auth, client)
	if err != nil {
		return Login{}, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	about, err := server.Ping(pingCtx)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	// A server that will not count its albums still accepted the login, so the count is only
	// left unknown.
	_, total, err := server.AlbumList(pingCtx, sources.SortAdded, 0, 1)
	if err != nil {
		total = TotalUnknown
	}

	return Login{Software: about, Albums: total}, nil
}

// Add logs in to a Subsonic server and adds it as a source. Only the credential fields
// of auth reach the secrets store: the salted token, never the password it came from, or the
// API key. Nothing is stored unless the server accepts the login.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the source name, checked with [accounts.CheckName] before the server is asked.
//   - rawURL: the server address.
//   - auth: the credentials.
//   - client: the HTTP client.
//
// Returns:
//   - accounts.Account: the added account.
//   - Login: what the server reported.
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists], a
//     [LogIn] failure, or the secrets or database failure.
func Add(
	ctx context.Context, db *store.Store, creds secrets.Store, name, rawURL string, auth Auth,
	client *http.Client,
) (accounts.Account, Login, error) {
	err := accounts.CheckName(name)
	if err != nil {
		return accounts.Account{}, Login{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	login, err := LogIn(ctx, rawURL, auth, client)
	if err != nil {
		return accounts.Account{}, Login{}, err
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSubsonic, Name: name, URL: rawURL, User: auth.User,
		Server: login.Software.Type,
		Extra:  nil, Fields: nil, ID: 0, InSearch: true,
	}

	added, err := accounts.Add(ctx, db, creds, &acct, auth.Fields())
	if err != nil {
		return accounts.Account{}, Login{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return added, login, nil
}

// Relink logs in to a Subsonic source the user signs in to again and stores the new
// credential fields, keeping its ID and name. Nothing is stored unless the server accepts the
// login.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - rawURL: the server address.
//   - auth: the credentials.
//   - client: the HTTP client.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: a [LogIn] failure, [accounts.ErrNoAccount], or the secrets or database
//     failure.
func Relink(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, rawURL string,
	auth Auth, client *http.Client,
) (accounts.Account, error) {
	_, err := LogIn(ctx, rawURL, auth, client)
	if err != nil {
		return accounts.Account{}, err
	}

	again := *acct

	again.URL, again.User = rawURL, auth.User

	relinked, err := accounts.Relink(ctx, db, creds, &again, auth.Fields())
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return relinked, nil
}
