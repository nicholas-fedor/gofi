// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Status is what gofi scrobble status reports of one service.
type Status struct {
	// Service names the service: [ListenBrainz], [Lastfm] or [Servers].
	Service string
	// User is the name of the linked account, or "".
	User string
	// Queued counts the plays waiting for the service.
	Queued int
	// Linked reports whether the service is linked. The servers need no link.
	Linked bool
}

// The secrets store items of the scrobbling services, one per credential field.
const (
	// itemListenBrainzToken is the ListenBrainz user token.
	itemListenBrainzToken = "scrobble/listenbrainz/token"
	// itemLastfmKey is the user's Last.fm API key.
	itemLastfmKey = "scrobble/lastfm/api-key"
	// itemLastfmSecret is the user's Last.fm shared secret.
	itemLastfmSecret = "scrobble/lastfm/secret"
	// itemLastfmSession is the Last.fm session key of the user's sign-in.
	itemLastfmSession = "scrobble/lastfm/session"
)

// ErrUnknownService is returned for a service gofi cannot link.
var ErrUnknownService = errors.New("unknown scrobbling service (use listenbrainz or lastfm)")

// StatusOf returns how a service stands. Whether it is linked, and its account, come from the
// links read. The waiting plays come from the scrobbler's latest report. Before the links are
// read, the status comes from the report alone. With no report, the links count the plays too.
//
// Parameters:
//   - service: the service, such as [ListenBrainz].
//   - links: the links read, as [Statuses] returns them, or nil before they are read.
//   - reports: the services of the scrobbler's latest report, or nil before the first one.
//
// Returns:
//   - Status: the service's status, unlinked and with nothing queued when neither knows it.
func StatusOf(service string, links []Status, reports []ServiceReport) Status {
	status := Status{Service: service, User: "", Queued: 0, Linked: false}

	at := slices.IndexFunc(reports, func(each ServiceReport) bool { return each.Service == service })
	if at >= 0 {
		status.Linked, status.Queued = reports[at].Linked, reports[at].Queued
	}

	if at := slices.IndexFunc(links, func(each Status) bool { return each.Service == service }); at >= 0 {
		status.Linked, status.User = links[at].Linked, links[at].User

		if len(reports) == 0 {
			status.Queued = links[at].Queued
		}
	}

	return status
}

// anyLinked reports whether a scrobbling service is linked, so gofi opens the secrets store at
// start even without a music server.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - bool: whether ListenBrainz or Last.fm is linked.
//   - error: the query failure.
func anyLinked(ctx context.Context, db *store.Store) (bool, error) {
	var links int

	err := db.Read().QueryRowContext(ctx, `SELECT count(*) FROM scrobble_links`).Scan(&links)
	if err != nil {
		return false, fmt.Errorf("read scrobble links: %w", err)
	}

	return links > 0, nil
}

// LinkListenBrainz stores a ListenBrainz token and records the link.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - token: the user token, already checked.
//   - user: the token's account.
//
// Returns:
//   - error: the secrets or database failure.
func LinkListenBrainz(
	ctx context.Context, db *store.Store, creds secrets.Store, token secrets.Secret, user string,
) error {
	return link(ctx, db, creds, ListenBrainz, user, map[string]secrets.Secret{itemListenBrainzToken: token})
}

// LinkLastfm stores the user's Last.fm API account and session key, and records the link.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - key: the API key.
//   - secret: the shared secret.
//   - session: the session key.
//   - user: the session's account.
//
// Returns:
//   - error: the secrets or database failure.
func LinkLastfm(
	ctx context.Context, db *store.Store, creds secrets.Store, key, secret, session secrets.Secret, user string,
) error {
	return link(ctx, db, creds, Lastfm, user, map[string]secrets.Secret{
		itemLastfmKey: key, itemLastfmSecret: secret, itemLastfmSession: session,
	})
}

// Statuses reports whether each service is linked and to which account. It counts the plays that
// wait for each. It reads only the database, so it never needs the secrets store.
//
// Parameters:
//   - ctx: bounds the queries.
//   - db: the database.
//
// Returns:
//   - []Status: ListenBrainz, Last.fm, then the music servers together.
//   - error: the query failure.
func Statuses(ctx context.Context, db *store.Store) ([]Status, error) {
	statuses := []Status{
		{Service: ListenBrainz, User: "", Queued: 0, Linked: false},
		{Service: Lastfm, User: "", Queued: 0, Linked: false},
		{Service: Servers, User: "", Queued: 0, Linked: false},
	}

	for i := range statuses[:2] {
		err := db.Read().QueryRowContext(ctx, `SELECT username FROM scrobble_links WHERE service = ?`,
			statuses[i].Service).Scan(&statuses[i].User)

		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, fmt.Errorf("read scrobble links: %w", err)
		default:
			statuses[i].Linked = true
		}
	}

	err := db.Read().QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE service = ?), count(*) FILTER (WHERE service = ?),
			count(*) FILTER (WHERE service NOT IN (?, ?))
		FROM scrobble_queue`, ListenBrainz, Lastfm, ListenBrainz, Lastfm).
		Scan(&statuses[0].Queued, &statuses[1].Queued, &statuses[2].Queued)
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	return statuses, nil
}

// Unlink removes a service's credentials, its link and the plays waiting for it, so a later
// link to another account sends none of them there. A credential that cannot be removed keeps
// the link, so it can be tried again.
//
// Parameters:
//   - ctx: bounds the calls.
//   - db: the database.
//   - creds: the secrets store.
//   - service: [ListenBrainz] or [Lastfm].
//
// Returns:
//   - error: [ErrUnknownService], or the secrets or database failure.
func Unlink(ctx context.Context, db *store.Store, creds secrets.Store, service string) error {
	items, err := itemsOf(service)
	if err != nil {
		return err
	}

	for _, item := range items {
		err = creds.Delete(ctx, item)
		if err != nil {
			return fmt.Errorf("remove %s credentials: %w", service, err)
		}
	}

	err = db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `DELETE FROM scrobble_links WHERE service = ?`, service)
		if execErr != nil {
			return fmt.Errorf("unlink %s: %w", service, execErr)
		}

		_, execErr = tx.ExecContext(ctx, `DELETE FROM scrobble_queue WHERE service = ?`, service)
		if execErr != nil {
			return fmt.Errorf("drop %s plays: %w", service, execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("unlink %s: %w", service, err)
	}

	return nil
}

// itemsOf returns the secrets store items of a service.
//
// Parameters:
//   - service: [ListenBrainz] or [Lastfm].
//
// Returns:
//   - []string: the items.
//   - error: [ErrUnknownService].
func itemsOf(service string) ([]string, error) {
	switch service {
	case ListenBrainz:
		return []string{itemListenBrainzToken}, nil
	case Lastfm:
		return []string{itemLastfmKey, itemLastfmSecret, itemLastfmSession}, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownService, service)
	}
}

// link stores a service's credentials and records the link, replacing any earlier one. The
// plays waiting for an earlier link stay, since they are the same user's. When the link cannot
// be recorded, the credentials are removed again.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - service: the service.
//   - user: the linked account.
//   - fields: the credentials by item.
//
// Returns:
//   - error: the secrets or database failure.
func link(
	ctx context.Context, db *store.Store, creds secrets.Store, service, user string, fields map[string]secrets.Secret,
) error {
	items, err := itemsOf(service)
	if err != nil {
		return err
	}

	for _, item := range items {
		err = creds.Set(ctx, item, fields[item])
		if err != nil {
			return fmt.Errorf("store %s credentials: %w", service, err)
		}
	}

	err = db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `
			INSERT INTO scrobble_links (service, username, linked) VALUES (?, ?, ?)
			ON CONFLICT (service) DO UPDATE SET username = excluded.username, linked = excluded.linked`,
			service, user, time.Now().Unix())

		return execErr //nolint:wrapcheck // The caller wraps it once.
	})
	if err != nil {
		var cleanup []error

		for _, item := range slices.Backward(items) {
			cleanup = append(cleanup, creds.Delete(ctx, item))
		}

		return errors.Join(fmt.Errorf("link %s: %w", service, err), errors.Join(cleanup...))
	}

	return nil
}
