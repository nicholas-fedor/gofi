// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Opener builds the server of one kind from an account and its stored credential fields,
// without contacting it.
//
// Parameters:
//   - acct: the account.
//   - fields: the stored credential fields.
//   - creds: the secrets store, which keeps the credentials a server renews.
//   - client: the HTTP client.
//
// Returns:
//   - source.Server: the server, whose items carry the account's [Account.Key].
//   - error: [ErrMissingDetails], or details the server cannot use, such as a bad address.
type Opener func(
	acct *Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (source.Server, error)

// Registrar receives playback sources by key.
type Registrar interface {
	Register(key string, player source.Player)
}

// Connection is an account and the server built from its stored credentials, or the reason the
// server could not be built.
type Connection struct {
	// Server is the account's server, or nil when Err is set.
	Server source.Server
	// Err is why the server could not be built, or nil. It matches [source.ErrSignIn] when
	// signing in again fixes it.
	Err error
	// Acct is the account.
	Acct Account
}

// Connector builds the servers of accounts with the [Opener] of each kind. The zero Connector
// knows no kind.
type Connector struct {
	// openers are the openers by account kind.
	openers map[string]Opener
}

// ErrUnknownKind is returned for an account kind the connector has no opener for.
var ErrUnknownKind = errors.New("unknown source kind")

// NewConnector returns a connector that builds each kind's servers with its opener.
//
// Parameters:
//   - openers: the openers by account kind, such as [KindSubsonic].
//
// Returns:
//   - Connector: the connector.
func NewConnector(openers map[string]Opener) Connector {
	return Connector{openers: maps.Clone(openers)}
}

// Connect builds the server of an account from its stored credentials. It reads the
// credentials and sends the server no request.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - source.Server: the server.
//   - error: [ErrUnknownKind], the credentials failure, which matches [source.ErrSignIn] for
//     credentials missing from the store, or the opener's failure.
//
//nolint:ireturn // Callers get the source.Server contract, whatever the account's kind.
func (c Connector) Connect(
	ctx context.Context, creds secrets.Store, acct *Account, client *http.Client,
) (source.Server, error) {
	open, ok := c.openers[acct.Kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	fields, err := Credentials(ctx, creds, acct)
	if err != nil {
		return nil, err
	}

	return open(acct, fields, creds, client)
}

// Enlist builds the server of one account and adds its playback source to registrar under the
// account's [Account.Key], as [Connector.Register] does for each account at startup and as
// adding a server while gofi runs does for the new one. Building the server sends it no request.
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
//     and matches [source.ErrSignIn] when signing in again fixes it. Nothing registers then.
func (c Connector) Enlist(
	ctx context.Context, creds secrets.Store, acct *Account, registrar Registrar, client *http.Client,
) Connection {
	server, err := c.Connect(ctx, creds, acct, client)
	if err != nil {
		return Connection{Server: nil, Err: fmt.Errorf("connect %s: %w", acct.Name, err), Acct: *acct}
	}

	player := server.Source()

	registrar.Register(acct.Key(), source.Player{Open: player, Seek: player, Warm: nil, Report: server})

	return Connection{Server: server, Err: nil, Acct: *acct}
}

// Register builds the server of every account and adds its playback source to registrar under
// the account's [Account.Key]. Building a server sends it no request. An account whose server
// cannot be built is still returned, with the reason, and the others still register. A YouTube
// or SoundCloud account ([IsService]) is no server, so it is left out, and its own source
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
//   - []Connection: one connection for each server account, in the order [List] gives, whose
//     Err matches [source.ErrSignIn] when signing in again fixes it.
//   - error: the failure to list the accounts.
func (c Connector) Register(
	ctx context.Context, db *store.Store, creds secrets.Store, registrar Registrar, client *http.Client,
) ([]Connection, error) {
	all, err := List(ctx, db)
	if err != nil {
		return nil, err
	}

	conns := make([]Connection, 0, len(all))

	for i := range all {
		if IsService(all[i].Kind) {
			continue
		}

		conns = append(conns, c.Enlist(ctx, creds, &all[i], registrar, client))
	}

	return conns, nil
}
