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
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// resolver finds the sender of each service, with its credentials read afresh each time from
// the store the secrets holder holds then.
type resolver struct {
	// deps reaches the database, the secrets store and the network.
	deps *Deps
}

// linkState is how a scrobbling service's link stands.
type linkState int

// Link states.
const (
	// linkNone is a service that is not linked.
	linkNone linkState = iota
	// linkActive is a linked service that took its sign-in when last called.
	linkActive
	// linkRefused is a linked service that refused the sign-in, which waits for a new login.
	linkRefused
)

var (
	// errNotLinked is matched for a service that is not linked or whose credentials are
	// missing. Such a service is skipped quietly.
	errNotLinked = errors.New("not linked")
	// errGone is returned for a server whose source was removed, so its plays can never go.
	errGone = fmt.Errorf("%w: the music server was removed", ErrRejected)
	// errNotConnected is returned for a server gofi has not connected, so its plays wait.
	errNotConnected = errors.New("the music server is not connected")
	// errPaused is returned for a service that refused the sign-in, so its plays wait quietly
	// for a new login.
	errPaused = errors.New("waits for a new sign-in")
)

// newResolver returns a resolver.
//
// Parameters:
//   - deps: the scrobbler's dependencies.
//
// Returns:
//   - *resolver: the resolver.
func newResolver(deps *Deps) *resolver {
	return &resolver{deps: deps}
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
//     credential or one that refused the sign-in, or the secrets failure.
func (r *resolver) credentials(ctx context.Context, service string, items ...string) ([]secrets.Secret, error) {
	state, err := r.link(ctx, service)
	if err != nil {
		return nil, err
	}

	switch state {
	case linkNone:
		return nil, errNotLinked
	case linkRefused:
		return nil, errPaused
	default:
	}

	creds, err := r.deps.Secrets.Open(ctx)
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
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

// link returns how a service's link stands.
//
// Parameters:
//   - ctx: bounds the query.
//   - service: the service.
//
// Returns:
//   - linkState: the link's state.
//   - error: the query failure.
func (r *resolver) link(ctx context.Context, service string) (linkState, error) {
	var refused bool

	err := r.deps.Store.Read().QueryRowContext(ctx,
		`SELECT refused IS NOT NULL FROM scrobble_links WHERE service = ?`, service).Scan(&refused)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return linkNone, nil
	case err != nil:
		return linkNone, fmt.Errorf("read scrobble links: %w", err)
	case refused:
		return linkRefused, nil
	default:
		return linkActive, nil
	}
}

// refuse records that a service refused the link's sign-in, so it waits for a new login.
//
// Parameters:
//   - ctx: bounds the write.
//   - service: the service.
//
// Returns:
//   - error: the write failure.
func (r *resolver) refuse(ctx context.Context, service string) error {
	err := r.deps.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `UPDATE scrobble_links SET refused = ? WHERE service = ?`,
			time.Now().Unix(), service)

		return execErr //nolint:wrapcheck // Wrapped below.
	})
	if err != nil {
		return fmt.Errorf("record the refused sign-in: %w", err)
	}

	return nil
}

// sender returns the sender of a service: a linked service by its name, or a music server by
// its source key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - name: the service's name, or the server's source key.
//
// Returns:
//   - Sender: the sender.
//   - error: a failure that skips the service quietly when it is not linked, a refusal for a
//     removed music server, whose plays can never go, or the secrets or connection failure.
//
//nolint:ireturn // Each service has its own sender.
func (r *resolver) sender(ctx context.Context, name string) (Sender, error) {
	service, ok := r.deps.service(name)
	if !ok {
		return r.server(ctx, name)
	}

	values, err := r.credentials(ctx, name, service.Items()...)
	if err != nil {
		return nil, err
	}

	return service.Open(values, r.deps.HTTP) //nolint:wrapcheck // Each service names itself.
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
//   - serverSender: the sender.
//   - error: a refusal for a removed source, whose plays can never go. A failure that keeps the
//     plays waiting for a source gofi has not connected. Otherwise the read failure.
func (r *resolver) server(ctx context.Context, key string) (serverSender, error) {
	all, err := accounts.List(ctx, r.deps.Store)
	if err != nil {
		return serverSender{server: nil}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !slices.ContainsFunc(all, func(acct accounts.Account) bool { return acct.Key() == key }) {
		return serverSender{server: nil}, fmt.Errorf("%w: %s", errGone, key)
	}

	player, err := r.deps.Players.Lookup(key)
	if err != nil || player.Report == nil {
		return serverSender{server: nil}, fmt.Errorf("%w: %s", errNotConnected, key)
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
