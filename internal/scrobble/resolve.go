// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// resolver finds the sender of each service, with its credentials read afresh each time.
type resolver struct {
	// deps reaches the database, the secrets store and the network.
	deps *Deps
	// opened is the secrets store once opened, or nil before.
	opened secrets.Store
}

var (
	// errNotLinked is matched for a service that is not linked or whose credentials are
	// missing. Such a service is skipped quietly.
	errNotLinked = errors.New("not linked")
	// errGone is returned for a server whose source was removed, so its plays can never go.
	errGone = fmt.Errorf("%w: the music server was removed", errRejected)
	// errNotConnected is returned for a server gofi has not connected, so its plays wait.
	errNotConnected = errors.New("the music server is not connected")
)

// newResolver returns a resolver that has opened nothing yet.
//
// Parameters:
//   - deps: the scrobbler's dependencies.
//
// Returns:
//   - *resolver: the resolver.
func newResolver(deps *Deps) *resolver {
	return &resolver{deps: deps, opened: nil}
}

// credentials reads a linked service's credentials.
//
// Parameters:
//   - ctx: bounds the reads.
//   - service: the service.
//   - items: the items to read.
//
// Returns:
//   - []secrets.Secret: the credentials, in the order of items.
//   - error: a failure that skips the service quietly, for a service without a link or a
//     credential, or the secrets failure.
func (r *resolver) credentials(ctx context.Context, service string, items ...string) ([]secrets.Secret, error) {
	linked, err := r.linked(ctx, service)
	if err != nil {
		return nil, err
	}

	if !linked {
		return nil, errNotLinked
	}

	creds, err := r.creds(ctx)
	if err != nil {
		return nil, err
	}

	values := make([]secrets.Secret, 0, len(items))

	for _, item := range items {
		value, getErr := creds.Get(ctx, item)
		if errors.Is(getErr, secrets.ErrNotFound) {
			return nil, fmt.Errorf("%w: %s credentials are missing (log in again)", errNotLinked, service)
		}

		if getErr != nil {
			return nil, fmt.Errorf("read %s credentials: %w", service, getErr)
		}

		values = append(values, value)
	}

	return values, nil
}

// creds returns the secrets store, opened on first use.
//
// Parameters:
//   - ctx: bounds the open.
//
// Returns:
//   - secrets.Store: the store.
//   - error: the open failure.
//
//nolint:ireturn // The backend is chosen at run time.
func (r *resolver) creds(ctx context.Context) (secrets.Store, error) {
	if r.opened != nil {
		return r.opened, nil
	}

	opened, err := r.deps.Secrets(ctx)
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	r.opened = opened

	return opened, nil
}

// lastfm returns the Last.fm sender.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - sender: the sender.
//   - error: a failure that skips the service quietly when it is not linked or misses a
//     credential, or the secrets failure.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) lastfm(ctx context.Context) (sender, error) {
	values, err := r.credentials(ctx, Lastfm, itemLastfmKey, itemLastfmSecret, itemLastfmSession)
	if err != nil {
		return nil, err
	}

	client, err := lastfm.New(r.deps.Endpoints.Lastfm, values[0], values[1], r.deps.HTTP)
	if err != nil {
		return nil, fmt.Errorf("last.fm: %w", err)
	}

	return lastfmSender{client: client, session: values[2]}, nil
}

// linked reports whether ListenBrainz or Last.fm is linked.
//
// Parameters:
//   - ctx: bounds the query.
//   - service: the service.
//
// Returns:
//   - bool: whether a link is recorded.
//   - error: the query failure.
func (r *resolver) linked(ctx context.Context, service string) (bool, error) {
	var one int

	err := r.deps.Store.Read().QueryRowContext(ctx, `SELECT 1 FROM scrobble_links WHERE service = ?`, service).
		Scan(&one)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("read scrobble links: %w", err)
	default:
		return true, nil
	}
}

// listenBrainz returns the ListenBrainz sender.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - sender: the sender.
//   - error: a failure that skips the service quietly when it is not linked or misses a
//     credential, or the secrets failure.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) listenBrainz(ctx context.Context) (sender, error) {
	values, err := r.credentials(ctx, ListenBrainz, itemListenBrainzToken)
	if err != nil {
		return nil, err
	}

	client, err := listenbrainz.New(r.deps.Endpoints.ListenBrainz, r.deps.HTTP)
	if err != nil {
		return nil, fmt.Errorf("listenbrainz: %w", err)
	}

	return listenBrainzSender{client: client, token: values[0]}, nil
}

// sender returns the sender of a service: ListenBrainz, Last.fm, or a music server by its
// source key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - service: the service.
//
// Returns:
//   - sender: the sender.
//   - error: a failure that skips the service quietly when it is not linked, a refusal for a
//     removed music server, whose plays can never go, or the secrets or connection failure.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) sender(ctx context.Context, service string) (sender, error) {
	switch service {
	case ListenBrainz:
		return r.listenBrainz(ctx)
	case Lastfm:
		return r.lastfm(ctx)
	default:
		return r.server(ctx, service)
	}
}

// server returns the sender of the music server with a source key: the reporter of the server
// gofi connected for the source. The sources are listed each time, so a removed server reports
// nothing more. A server gofi has not connected keeps its plays waiting.
//
// Parameters:
//   - ctx: bounds the reads.
//   - key: the source key, such as subsonic:3.
//
// Returns:
//   - sender: the sender.
//   - error: a refusal for a removed source, whose plays can never go. A failure that keeps the
//     plays waiting for a source gofi has not connected. Otherwise the read failure.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) server(ctx context.Context, key string) (sender, error) {
	all, err := accounts.List(ctx, r.deps.Store)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !slices.ContainsFunc(all, func(acct accounts.Account) bool { return acct.Key() == key }) {
		return nil, fmt.Errorf("%w: %s", errGone, key)
	}

	player, err := r.deps.Players.Lookup(key)
	if err != nil || player.Report == nil {
		return nil, fmt.Errorf("%w: %s", errNotConnected, key)
	}

	return serverSender{server: player.Report}, nil
}

// isServer reports whether a source names a music server by a source key, such as subsonic:3.
// Local files, radio and streaming services hear of no plays. A streaming service's key, such as
// youtube:7 or soundcloud:8, looks like a server's but names no music server.
//
// Parameters:
//   - key: the track's source.
//
// Returns:
//   - bool: whether the source is a music server.
func isServer(key string) bool {
	kind, _, keyed := strings.Cut(key, ":")

	return keyed && !accounts.IsService(kind)
}
