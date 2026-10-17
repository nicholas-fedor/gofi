// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Registrar receives playback sources by key.
type Registrar interface {
	Register(name string, src sources.Source)
}

// Connection is an account and the server built from its stored credentials, or the reason the
// server could not be built.
type Connection struct {
	// Server is the account's server, or nil when Err is set.
	Server sources.Server
	// Err is why the server could not be built, or nil. It matches [sources.ErrSignIn] when signing in
	// again fixes it.
	Err error
	// Acct is the account.
	Acct accounts.Account
}

// ErrUnknownKind is returned for a source kind gofi cannot connect to.
var ErrUnknownKind = errors.New("unknown source kind")

// Kinds returns every source kind gofi can connect to.
//
// Returns:
//   - []string: the kinds.
func Kinds() []string {
	return []string{accounts.KindSubsonic, accounts.KindJellyfin, accounts.KindPlex}
}

// Connect builds the server of an account from its stored credentials. It reads the
// credentials but sends no request to the server. The failures of the server and of its
// playback source that signing in again fixes match [sources.ErrSignIn].
//
// Parameters:
//   - ctx: bounds reading the credentials.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - Server: the server, whose items carry the account's [accounts.Account.Key]. It is also a
//     [sources.ArtistBrowser], a [sources.TrackBrowser] or a [sources.PlaylistBrowser] exactly
//     when the server of its kind is.
//   - error: [ErrUnknownKind], or the credentials failure, which matches [sources.ErrSignIn] for
//     credentials missing from the store.
//
//nolint:ireturn // Callers get the sources.Server contract, whatever the account's kind.
func Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (sources.Server, error) {
	if !slices.Contains(Kinds(), acct.Kind) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	fields, err := accounts.Credentials(ctx, creds, acct)
	if errors.Is(err, secrets.ErrNotFound) {
		// A credential the store does not hold is one a new sign-in stores again.
		return nil, fmt.Errorf("%w: %w", sources.ErrSignIn, err)
	}

	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var server sources.Server

	switch acct.Kind {
	case accounts.KindSubsonic:
		server, err = subsonic.Open(acct, fields, client)
	case accounts.KindJellyfin:
		server, err = newJellyfinServer(acct, fields, client)
	case accounts.KindPlex:
		server, err = newPlexServer(acct, fields, creds, client)
	default:
		err = fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	if err != nil {
		return nil, err
	}

	return server, nil
}

// Register builds the server of every account and adds its playback source to registrar under
// the account's [accounts.Account.Key]. Building a server sends it no request. An account whose server cannot be
// built is still returned, with the reason, and the others still register. A YouTube or
// SoundCloud account ([accounts.IsService]) is no server, so it is left out, and its own source
// package registers it.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database.
//   - creds: the secrets store.
//   - registrar: receives the sources.
//   - client: the HTTP client.
//
// Returns:
//   - []Connection: one connection for each server account, in the order [accounts.List] gives,
//     whose Err matches [sources.ErrSignIn] when signing in again fixes it.
//   - error: the failure to list the accounts.
func Register(
	ctx context.Context, db *store.Store, creds secrets.Store, registrar Registrar, client *http.Client,
) ([]Connection, error) {
	all, err := accounts.List(ctx, db)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	conns := make([]Connection, 0, len(all))

	for i := range all {
		if accounts.IsService(all[i].Kind) {
			continue
		}

		conns = append(conns, Enlist(ctx, creds, &all[i], registrar, client))
	}

	return conns, nil
}

// Enlist builds the server of one account and adds its playback source to registrar under the
// account's [accounts.Account.Key], as [Register] does for each account at startup and as adding a server while
// gofi runs does for the new one. Building the server sends it no request.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - registrar: receives the source.
//   - client: the HTTP client.
//
// Returns:
//   - Connection: the account's connection, whose Err says why its server could not be built
//     and matches [sources.ErrSignIn] when signing in again fixes it. Nothing registers then.
func Enlist(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, registrar Registrar, client *http.Client,
) Connection {
	server, err := Connect(ctx, creds, acct, client)
	if err != nil {
		return Connection{Server: nil, Err: fmt.Errorf("connect %s: %w", acct.Name, err), Acct: *acct}
	}

	registrar.Register(acct.Key(), server.Source())

	return Connection{Server: server, Err: nil, Acct: *acct}
}
