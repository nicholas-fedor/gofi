// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"net/http"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Connection is a SoundCloud account and the source built from it, or the reason the source
// could not be built.
type Connection struct {
	// Source is the account's source, which browses, searches and plays it, or nil when Err is
	// set.
	Source *Source
	// Err is why the source could not be built, or nil. It matches [source.ErrSignIn] when
	// signing in again fixes it.
	Err error
	// Acct is the account.
	Acct accounts.Account
}

// Enlist builds the source of a SoundCloud account as startup does, and registers it under the
// account's key when it built, in place of any source there. Each source is built once, so one
// session spends the account's refresh tokens.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store, or nil when none was opened.
//   - client: the HTTP client.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//   - registrar: receives the source.
//
// Returns:
//   - Connection: the account's connection, whose Err says why its source could not be built,
//     such as a sign-in the store does not hold. Nothing registers then.
func Enlist(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client, base string,
	registrar accounts.Registrar,
) Connection {
	src, err := Connect(ctx, creds, acct, client, base)
	if err != nil {
		return Connection{Source: nil, Err: err, Acct: *acct}
	}

	registrar.Register(acct.Key(), source.Player{Open: src, Seek: src, Warm: nil, Report: nil})

	return Connection{Source: src, Err: nil, Acct: *acct}
}

// Register registers a SoundCloud source for every SoundCloud account, under the account's key,
// as [Enlist] does. A source whose sign-in cannot be read, such as while no secrets store is
// open, comes back with the reason and registers nothing.
//
// Parameters:
//   - ctx: bounds the query and the credential reads.
//   - db: the database with the accounts.
//   - registrar: receives the sources.
//   - creds: the secrets store startup opened, or nil.
//   - client: the HTTP client.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//   - log: the logger for an account list that cannot be read.
//
// Returns:
//   - []Connection: the SoundCloud accounts' connections, in the order of the accounts.
func Register(
	ctx context.Context, db *store.Store, registrar accounts.Registrar, creds secrets.Store, client *http.Client,
	base string, log *zerolog.Logger,
) []Connection {
	all, err := accounts.List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("SoundCloud is off")

		return nil
	}

	all = slices.DeleteFunc(all, func(acct accounts.Account) bool { return acct.Kind != accounts.KindSoundCloud })

	conns := make([]Connection, 0, len(all))
	for i := range all {
		conns = append(conns, Enlist(ctx, &all[i], creds, client, base, registrar))
	}

	return conns
}
