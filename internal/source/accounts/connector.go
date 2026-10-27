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
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Registrar receives playback sources by key.
type Registrar interface {
	Register(key string, player source.Player)
}

// Connector builds the servers of accounts with the [Kind] of each. The zero Connector knows no
// kind.
type Connector struct {
	// kinds are the kinds, by account kind.
	kinds map[string]Kind
}

// ErrUnknownKind is returned for an account kind the connector and the manager were not given.
var ErrUnknownKind = errors.New("unknown source kind")

// NewConnector returns a connector that builds the servers of each kind with that kind.
//
// Parameters:
//   - kinds: the kinds, by account kind, such as [KindSubsonic].
//
// Returns:
//   - Connector: the connector.
func NewConnector(kinds map[string]Kind) Connector {
	return Connector{kinds: maps.Clone(kinds)}
}

// Check signs in to the source of an account with its stored credentials, as its kind's Check
// does, and stores nothing.
//
// Parameters:
//   - ctx: bounds the reads and the sign-in.
//   - creds: the secrets store, which keeps the tokens a service renews.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - signin.Result: what the sign-in found, such as the software the service runs.
//   - error: [ErrUnknownKind], the secrets failure, or the sign-in's failure.
func (c Connector) Check(
	ctx context.Context, creds secrets.Store, acct *Account, client *http.Client,
) (signin.Result, error) {
	kind, ok := c.kinds[acct.Kind]
	if !ok {
		return signin.Result{}, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	return check(ctx, creds, kind, acct, client)
}

// Connect builds the source of an account and the player that plays it with the account's kind,
// from its stored credentials. It sends the service no request. An account of a kind the
// connector does not know comes back failing with [ErrUnknownKind], as [Serve] returns it.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the source, whose Err says why it could not be built and matches
//     [source.ErrSignIn] when signing in again fixes it.
//   - source.Player: the source's player, or the zero Player when it could not be built.
func (c Connector) Connect(
	ctx context.Context, creds secrets.Store, acct *Account, client *http.Client,
) (source.Connection, source.Player) {
	kind, ok := c.kinds[acct.Kind]
	if !ok {
		return served(acct, nil, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind))
	}

	return kind.Connect(ctx, acct, creds, client)
}

// Enlist builds the source of one account and adds its player to registrar under the account's
// [Account.Key], as [Connector.Register] does for each account at startup and as adding a source
// while gofi runs does for the new one. Building it sends the service no request.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - registrar: receives the player.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the account's source, whose Err says why it could not be built and
//     matches [source.ErrSignIn] when signing in again fixes it. Nothing registers then.
func (c Connector) Enlist(
	ctx context.Context, creds secrets.Store, acct *Account, registrar Registrar, client *http.Client,
) source.Connection {
	conn, player := c.Connect(ctx, creds, acct, client)
	if conn.Err == nil {
		registrar.Register(acct.Key(), player)
	}

	return conn
}

// Register builds the source of every account and adds its player to registrar under the
// account's [Account.Key]. Building a source sends its service no request. An account whose
// source cannot be built is still returned, with the reason, and the others still register.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database.
//   - creds: the secrets store, or nil when no source keeps credentials.
//   - registrar: receives the players.
//   - client: the HTTP client.
//
// Returns:
//   - []source.Connection: one source for each account, in the order [List] gives, whose Err
//     matches [source.ErrSignIn] when signing in again fixes it.
//   - error: the failure to list the accounts.
func (c Connector) Register(
	ctx context.Context, db *store.Store, creds secrets.Store, registrar Registrar, client *http.Client,
) ([]source.Connection, error) {
	all, err := List(ctx, db)
	if err != nil {
		return nil, err
	}

	return c.enlistAll(ctx, all, creds, registrar, client), nil
}

// enlistAll builds the source of each account and registers the ones that build, as
// [Connector.Enlist] does.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - all: the accounts.
//   - creds: the secrets store, or nil when no source keeps credentials.
//   - registrar: receives the players.
//   - client: the HTTP client.
//
// Returns:
//   - []source.Connection: the sources, in the order of all.
func (c Connector) enlistAll(
	ctx context.Context, all []Account, creds secrets.Store, registrar Registrar, client *http.Client,
) []source.Connection {
	conns := make([]source.Connection, 0, len(all))
	for i := range all {
		conns = append(conns, c.Enlist(ctx, creds, &all[i], registrar, client))
	}

	return conns
}
