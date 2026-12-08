// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/mirror"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Connector builds the servers of accounts with the [accounts.Kind] of each, and hands out what
// each kind declares. The zero Connector knows no kind.
type Connector struct {
	// kinds are the kinds, by account kind.
	kinds map[string]accounts.Kind
	// copies answers the listings of the music servers the connector builds from the mirror's
	// copies, or is nil in a process that does not update the copies.
	copies *mirror.Keeper
}

// ErrUnknownKind is returned for an account kind the connector and the manager were not given.
var ErrUnknownKind = errors.New("unknown source kind")

// NewConnector returns a connector that builds the servers of each kind with that kind. Its music
// servers answer every listing themselves.
//
// Parameters:
//   - kinds: the kinds, by account kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - Connector: the connector.
func NewConnector(kinds map[string]accounts.Kind) Connector {
	return Connector{kinds: maps.Clone(kinds), copies: nil}
}

// Declaration returns what a kind of source declares of itself to the frontends, as
// [accounts.Kind.Declaration] does.
//
// Parameters:
//   - kind: the account kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - accounts.Declaration: the declaration.
//   - error: [ErrUnknownKind] for a kind the connector was not given.
func (c Connector) Declaration(kind string) (accounts.Declaration, error) {
	signer, err := c.accountKind(kind)
	if err != nil {
		return accounts.Declaration{}, err
	}

	return signer.Declaration(), nil
}

// Mirrored returns the connector with its music servers listing from the mirror's copies, as the
// running gofi's do.
//
// Parameters:
//   - copies: the keeper that updates the copies, or nil for servers that answer every listing
//     themselves.
//
// Returns:
//   - Connector: the connector.
func (c Connector) Mirrored(copies *mirror.Keeper) Connector {
	c.copies = copies

	return c
}

// accountKind returns the kind the connector builds the sources of a kind of account with, for what
// signs in to one, such as a command that adds a source.
//
// Parameters:
//   - name: the account kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - Kind: the kind.
//   - error: [ErrUnknownKind] for a kind the connector was not given.
//
//nolint:ireturn // Each kind is its own type behind the contract.
func (c Connector) accountKind(name string) (accounts.Kind, error) {
	kind, ok := c.kinds[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, name)
	}

	return kind, nil
}

// connect builds the source of an account and the player that plays it with the account's kind,
// from its stored credentials. It sends the service no request. A music server lists from the
// mirror's copies where the connector was given their keeper. An account of a kind the
// connector does not know comes back failing with [ErrUnknownKind], as [accounts.Serve] returns it.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the source with its player. A source that could not be built has the
//     zero Player and an Err that says why. The Err matches [source.ErrSignIn] when signing in
//     again fixes it.
func (c Connector) connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) source.Connection {
	kind, err := c.accountKind(acct.Kind)
	if err != nil {
		return accounts.Served(acct, "", nil, nil, err)
	}

	conn := kind.Connect(ctx, acct, creds, client)
	if c.copies == nil {
		return conn
	}

	return c.copies.Serve(&conn)
}

// enlist builds the source of one account and lists it in registry with its player. Startup
// does this for each account. Adding a source while gofi runs does it for the new one. Building
// the source sends the service no request.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - registry: lists the source.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the account's source, whose Err says why it could not be built and
//     matches [source.ErrSignIn] when signing in again fixes it. It plays nothing then.
func (c Connector) enlist(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, registry *source.Registry, client *http.Client,
) source.Connection {
	conn := c.connect(ctx, creds, acct, client)
	registry.Put(&conn)

	return conn
}

// enlistAll builds the source of each account and lists it in registry with its player.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - all: the accounts.
//   - creds: the secrets store, or nil when no source keeps credentials.
//   - registry: lists the sources.
//   - client: the HTTP client.
//
// Returns:
//   - []source.Connection: the sources, in the order of all.
func (c Connector) enlistAll(
	ctx context.Context, all []accounts.Account, creds secrets.Store, registry *source.Registry, client *http.Client,
) []source.Connection {
	conns := make([]source.Connection, 0, len(all))
	for i := range all {
		conns = append(conns, c.enlist(ctx, creds, &all[i], registry, client))
	}

	return conns
}
