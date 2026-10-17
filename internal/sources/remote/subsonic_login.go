// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// SubsonicLogin is what a Subsonic server that accepted a login reports.
type SubsonicLogin struct {
	// sources.Server is what the server says about itself.
	Server subsonic.Server
	// Albums is how many albums the server holds, or [subsonic.TotalUnknown] when it does not
	// say.
	Albums int
}

// LoginSubsonic logs in to a Subsonic server and reads what it says about itself and how many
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
//   - SubsonicLogin: what the server reports.
//   - error: [subsonic.ErrBadURL], a login failure such as [subsonic.ErrBadCredentials], or the
//     call failure.
func LoginSubsonic(ctx context.Context, rawURL string, auth subsonic.Auth, client *http.Client) (SubsonicLogin, error) {
	server, err := subsonic.New(rawURL, auth, client)
	if err != nil {
		return SubsonicLogin{}, err //nolint:wrapcheck // The callers name the source.
	}

	pingCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	about, err := server.Ping(pingCtx)
	if err != nil {
		return SubsonicLogin{}, fmt.Errorf("log in: %w", err)
	}

	// A server that will not count its albums still accepted the login, so the count is only
	// left unknown.
	_, total, err := server.AlbumList(pingCtx, sources.SortAdded, 0, 1)
	if err != nil {
		total = subsonic.TotalUnknown
	}

	return SubsonicLogin{Server: about, Albums: total}, nil
}

// AddSubsonic logs in to a Subsonic server and adds it as a source. Only the credential fields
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
//   - SubsonicLogin: what the server reported.
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists], a
//     [LoginSubsonic] failure, or the secrets or database failure.
func AddSubsonic(
	ctx context.Context, db *store.Store, creds secrets.Store, name, rawURL string, auth subsonic.Auth,
	client *http.Client,
) (accounts.Account, SubsonicLogin, error) {
	err := accounts.CheckName(name)
	if err != nil {
		return accounts.Account{}, SubsonicLogin{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	login, err := LoginSubsonic(ctx, rawURL, auth, client)
	if err != nil {
		return accounts.Account{}, SubsonicLogin{}, err
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSubsonic, Name: name, URL: rawURL, User: auth.User,
		Server: login.Server.Type,
		Extra:  nil, Fields: nil, ID: 0, InSearch: true,
	}

	added, err := accounts.Add(ctx, db, creds, &acct, auth.Fields())
	if err != nil {
		return accounts.Account{}, SubsonicLogin{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return added, login, nil
}

// RelinkSubsonic logs in to a Subsonic source the user signs in to again and stores the new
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
//   - error: a [LoginSubsonic] failure, [accounts.ErrNoAccount], or the secrets or database
//     failure.
func RelinkSubsonic(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, rawURL string,
	auth subsonic.Auth, client *http.Client,
) (accounts.Account, error) {
	_, err := LoginSubsonic(ctx, rawURL, auth, client)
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

// DescribeSubsonic names a Subsonic server's software and version.
//
// Parameters:
//   - server: what the server reported.
//
// Returns:
//   - string: such as "navidrome 0.53.3", the software alone when it names no version, or
//     "Subsonic API 1.16.1" when the server does not name its software.
func DescribeSubsonic(server *subsonic.Server) string {
	if server.Type == "" {
		return "Subsonic API " + server.API
	}

	if server.Version == "" {
		return server.Type
	}

	return server.Type + " " + server.Version
}
