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
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Registrar lists the sources of the accounts and plays them, as [source.Registry] does.
type Registrar interface {
	// Put lists a source in place of any with its key. Its player plays the source's items,
	// and a source that could not be built plays nothing.
	Put(conn *source.Connection)
}

// Connector builds the servers of accounts with the [accounts.Kind] of each, and hands out what
// each kind declares. The zero Connector knows no kind.
type Connector struct {
	// kinds are the kinds, by account kind.
	kinds map[string]accounts.Kind
}

// ErrUnknownKind is returned for an account kind the connector and the manager were not given.
var ErrUnknownKind = errors.New("unknown source kind")

// NewConnector returns a connector that builds the servers of each kind with that kind.
//
// Parameters:
//   - kinds: the kinds, by account kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - Connector: the connector.
func NewConnector(kinds map[string]accounts.Kind) Connector {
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
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (signin.Result, error) {
	kind, err := c.Kind(acct.Kind)
	if err != nil {
		return signin.Result{}, err
	}

	return accounts.Check(ctx, creds, kind, acct, client) //nolint:wrapcheck // accounts errors already say what failed.
}

// Connect builds the source of an account and the player that plays it with the account's kind,
// from its stored credentials. It sends the service no request. An account of a kind the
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
func (c Connector) Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) source.Connection {
	kind, err := c.Kind(acct.Kind)
	if err != nil {
		return accounts.Served(acct, "", nil, nil, err)
	}

	return kind.Connect(ctx, acct, creds, client)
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
	signer, err := c.Kind(kind)
	if err != nil {
		return accounts.Declaration{}, err
	}

	return signer.Declaration(), nil
}

// Enlist builds the source of one account and lists it in registrar with its player. Startup
// does this for each account. Adding a source while gofi runs does it for the new one. Building
// the source sends the service no request.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - registrar: lists the source.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the account's source, whose Err says why it could not be built and
//     matches [source.ErrSignIn] when signing in again fixes it. It plays nothing then.
func (c Connector) Enlist(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, registrar Registrar, client *http.Client,
) source.Connection {
	conn := c.Connect(ctx, creds, acct, client)
	registrar.Put(&conn)

	return conn
}

// Kind returns the kind the connector builds the sources of a kind of account with, for what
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
func (c Connector) Kind(name string) (accounts.Kind, error) {
	kind, ok := c.kinds[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, name)
	}

	return kind, nil
}

// enlistAll builds the source of each account and lists it, as [Connector.Enlist] does.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - all: the accounts.
//   - creds: the secrets store, or nil when no source keeps credentials.
//   - registrar: lists the sources.
//   - client: the HTTP client.
//
// Returns:
//   - []source.Connection: the sources, in the order of all.
func (c Connector) enlistAll(
	ctx context.Context, all []accounts.Account, creds secrets.Store, registrar Registrar, client *http.Client,
) []source.Connection {
	conns := make([]source.Connection, 0, len(all))
	for i := range all {
		conns = append(conns, c.Enlist(ctx, creds, &all[i], registrar, client))
	}

	return conns
}
