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

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// resolver finds the sender of each service, with its credentials read afresh each time.
type resolver struct {
	// deps reaches the database, the secrets store and the network.
	deps *Deps
	// opened is the secrets store once opened, or nil before.
	opened secrets.Store
	// servers holds the servers connected so far, by source key.
	servers map[string]sources.Server
}

var (
	// errNotLinked is matched for a service that is not linked, or whose credentials are
	// missing, which is skipped quietly.
	errNotLinked = errors.New("not linked")
	// errGone is returned for a server whose source was removed, so its plays can never go.
	errGone = fmt.Errorf("%w: the music server was removed", errRejected)
)

// newResolver returns a resolver that has opened nothing yet.
//
// Parameters:
//   - deps: the scrobbler's dependencies.
//
// Returns:
//   - *resolver: the resolver.
func newResolver(deps *Deps) *resolver {
	return &resolver{deps: deps, opened: nil, servers: map[string]sources.Server{}}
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
//   - error: errNotLinked for a service without a link or a credential, or the secrets failure.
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
//   - error: errNotLinked, or the secrets failure.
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
//   - error: errNotLinked, or the secrets failure.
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
//   - error: errNotLinked, errGone, or the secrets or connection failure.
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

// server returns the sender of the music server with a source key, connected on first use and
// kept for the run. The sources are listed each time, so a removed server reports nothing more.
//
// Parameters:
//   - ctx: bounds the reads.
//   - key: the source key, such as navidrome:3.
//
// Returns:
//   - sender: the sender.
//   - error: errGone for a source that no longer exists, or the secrets or connection failure.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) server(ctx context.Context, key string) (sender, error) {
	all, err := accounts.List(ctx, r.deps.Store)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	idx := slices.IndexFunc(all, func(acct accounts.Account) bool { return acct.Key() == key })
	if idx < 0 {
		return nil, fmt.Errorf("%w: %s", errGone, key)
	}

	if server, ok := r.servers[key]; ok {
		return serverSender{server: server}, nil
	}

	creds, err := r.creds(ctx)
	if err != nil {
		return nil, err
	}

	server, err := remote.Connect(ctx, creds, &all[idx], r.deps.HTTP)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", all[idx].Name, err)
	}

	r.servers[key] = server

	return serverSender{server: server}, nil
}

// isServer reports whether a source names a music server: a source key, such as navidrome:3,
// rather than local, radio or a streaming service, such as youtube:7 or soundcloud:8, which
// hears of no plays.
//
// Parameters:
//   - source: the track's source.
//
// Returns:
//   - bool: whether the source is a music server.
func isServer(source string) bool {
	kind, _, keyed := strings.Cut(source, ":")

	return keyed && !accounts.IsService(kind)
}
