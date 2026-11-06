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
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Status is what gofi scrobble status reports of one service.
type Status struct {
	// Setting is the setting that turns the service on and off.
	Setting settings.Key[bool]
	// Service names the service, such as [ListenBrainz], or [Servers] for the music servers.
	Service string
	// User is the name of the linked account, or "".
	User string
	// Queued counts the plays waiting for the service.
	Queued int
	// Linked reports whether the service is linked. The servers need no link.
	Linked bool
	// Refused reports whether the service refused the link's sign-in, so it waits for the user to
	// sign in again.
	Refused bool
}

// queued counts the plays waiting in one queue.
type queued struct {
	// service names the queue's service, or a music server's source key.
	service string
	// count counts the plays.
	count int
}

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
//   - Status: the service's status, unlinked and with nothing queued when neither knows it. Its
//     setting comes from the links, and is the zero key before they are read.
func StatusOf(service string, links []Status, reports []ServiceReport) Status {
	status := Status{
		Setting: settings.Key[bool]{}, Service: service, User: "", Queued: 0, Linked: false, Refused: false,
	}

	at := slices.IndexFunc(reports, func(each ServiceReport) bool { return each.Service == service })
	if at >= 0 {
		status.Linked, status.Queued = reports[at].Linked, reports[at].Queued
	}

	if at := slices.IndexFunc(links, func(each Status) bool { return each.Service == service }); at >= 0 {
		status.Setting, status.Linked, status.User = links[at].Setting, links[at].Linked, links[at].User
		status.Refused = links[at].Refused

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
//   - services: the scrobbling services.
//
// Returns:
//   - []Status: each service in its order, then the music servers together.
//   - error: the query failure.
func Statuses(ctx context.Context, db *store.Store, services Services) ([]Status, error) {
	statuses := make([]Status, 0, len(services)+1)

	for _, service := range services {
		status := Status{
			Setting: service.Setting(), Service: service.Name(), User: "", Queued: 0, Linked: false, Refused: false,
		}

		err := db.Read().QueryRowContext(ctx,
			`SELECT username, refused IS NOT NULL FROM scrobble_links WHERE service = ?`, status.Service).
			Scan(&status.User, &status.Refused)

		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, fmt.Errorf("read scrobble links: %w", err)
		default:
			status.Linked = true
		}

		statuses = append(statuses, status)
	}

	statuses = append(statuses, Status{
		Setting: settings.ScrobbleServers, Service: Servers, User: "", Queued: 0, Linked: false, Refused: false,
	})

	queued, err := store.Rows(ctx, db.Read(), scanQueued,
		`SELECT service, count(*) FROM scrobble_queue GROUP BY service`)
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	for _, each := range queued {
		at := slices.IndexFunc(statuses, func(status Status) bool { return status.Service == each.service })
		if isServer(each.service) {
			at = len(statuses) - 1
		}

		if at >= 0 {
			statuses[at].Queued += each.count
		}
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
//   - service: the service.
//
// Returns:
//   - error: the secrets or database failure.
func Unlink(ctx context.Context, db *store.Store, creds secrets.Store, unlinked Service) error {
	service := unlinked.Name()

	err := creds.Delete(ctx, unlinked.Items()...)
	if err != nil {
		return fmt.Errorf("remove %s credentials: %w", service, err)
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

// link stores a service's credentials and records the link, replacing any earlier one and its
// refused sign-in. The plays waiting for an earlier link stay, since they are the same user's,
// and are due at once. When the link cannot be recorded, the secrets store gets back what it
// held, so an earlier link keeps its credentials and a new one leaves none.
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
	err := secrets.Replace(ctx, creds, fields, func(ctx context.Context) error {
		return db.Write(ctx, func(tx *sql.Tx) error {
			nowSec := time.Now().Unix()

			_, execErr := tx.ExecContext(ctx, `
				INSERT INTO scrobble_links (service, username, linked) VALUES (?, ?, ?)
				ON CONFLICT (service) DO UPDATE
				SET username = excluded.username, linked = excluded.linked, refused = NULL`,
				service, user, nowSec)
			if execErr != nil {
				return fmt.Errorf("record the link: %w", execErr)
			}

			_, execErr = tx.ExecContext(ctx, `UPDATE scrobble_queue SET next_try = ? WHERE service = ?`, nowSec,
				service)
			if execErr != nil {
				return fmt.Errorf("send the waiting plays: %w", execErr)
			}

			return nil
		})
	})
	if err != nil {
		return fmt.Errorf("link %s: %w", service, err)
	}

	return nil
}

// scanQueued reads one queue's count.
//
// Parameters:
//   - rows: the rows, at a row of a service and its count.
//
// Returns:
//   - queued: the count.
//   - error: the read failure.
func scanQueued(rows *sql.Rows) (queued, error) {
	var each queued

	err := rows.Scan(&each.service, &each.count)
	if err != nil {
		return queued{}, fmt.Errorf("read queued plays: %w", err)
	}

	return each, nil
}
