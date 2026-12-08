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

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Status is what "gofi scrobble status" reports of one service.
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

// LinkState is how a scrobbling service's link stands.
type LinkState int

// Link states.
const (
	// LinkNone is a service that is not linked.
	LinkNone LinkState = iota
	// LinkActive is a linked service that took its sign-in when last called.
	LinkActive
	// LinkRefused is a linked service that refused the sign-in, which waits for a new login.
	LinkRefused
)

// StatusOf returns how a service stands. Whether it is linked, whether it refused the sign-in, and
// its account, come from the links read. The waiting plays come from the scrobbler's latest report.
// Before the links are read, the status comes from the report alone. With no report, the links
// count the plays too.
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
		status.Linked, status.Queued, status.Refused = reports[at].Linked, reports[at].Queued, reports[at].Refused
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

// AnyLinked reports whether a scrobbling service is linked, so gofi opens the secrets store at
// start even without a music server.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - bool: whether ListenBrainz or Last.fm is linked.
//   - error: the query failure.
func AnyLinked(ctx context.Context, db *store.Store) (bool, error) {
	var links int

	err := db.Read().QueryRowContext(ctx, `SELECT count(*) FROM scrobble_links`).Scan(&links)
	if err != nil {
		return false, fmt.Errorf("read scrobble links: %w", err)
	}

	return links > 0, nil
}

// LinkOf returns how a service's link stands.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - service: the service.
//
// Returns:
//   - LinkState: the link's state.
//   - error: the query failure.
func LinkOf(ctx context.Context, db *store.Store, service string) (LinkState, error) {
	var refused bool

	err := db.Read().QueryRowContext(ctx,
		`SELECT refused IS NOT NULL FROM scrobble_links WHERE service = ?`, service).Scan(&refused)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return LinkNone, nil
	case err != nil:
		return LinkNone, fmt.Errorf("read scrobble links: %w", err)
	case refused:
		return LinkRefused, nil
	default:
		return LinkActive, nil
	}
}

// RefuseLink records that a service refused the link's sign-in, so it waits for a new login.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - service: the service.
//
// Returns:
//   - error: the write failure.
func RefuseLink(ctx context.Context, db *store.Store, service string) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `UPDATE scrobble_links SET refused = ? WHERE service = ?`,
			time.Now().Unix(), service)

		return execErr //nolint:wrapcheck // Wrapped below.
	})
	if err != nil {
		return fmt.Errorf("record the refused sign-in: %w", err)
	}

	return nil
}

// IsServer reports whether a source key, such as subsonic:3, is that of a music server. Local
// files, radio and streaming services hear of no plays. A streaming service's key, such as
// youtube:7 or soundcloud:8, looks like a server's but belongs to no music server.
//
// Parameters:
//   - key: the track's source.
//
// Returns:
//   - bool: whether the source is a music server.
func IsServer(key string) bool {
	kind, _, keyed := strings.Cut(key, ":")

	return keyed && !accounts.IsService(kind)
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

	counts, err := queue.Counts(ctx, db)
	if err != nil {
		return nil, err //nolint:wrapcheck // The queue says what it read.
	}

	for _, each := range counts {
		at := slices.IndexFunc(statuses, func(status Status) bool { return status.Service == each.Service })
		if IsServer(each.Service) {
			at = len(statuses) - 1
		}

		if at >= 0 {
			statuses[at].Queued += each.Plays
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

		return queue.Forget(ctx, tx, service)
	})
	if err != nil {
		return fmt.Errorf("unlink %s: %w", service, err)
	}

	return nil
}

// Link stores a sign-in's credentials and records the service's link, replacing any earlier one and its
// refused sign-in. The plays waiting for an earlier link stay, since they are the same user's,
// and are due at once. When the link cannot be recorded, the secrets store gets back what it
// held. An earlier link then has its credentials again, and a new link leaves none behind.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - linked: the service.
//   - result: the sign-in's result, with the account and the credentials by item.
//
// Returns:
//   - error: the secrets or database failure.
func Link(ctx context.Context, db *store.Store, creds secrets.Store, linked Service, result *signin.Result) error {
	service, user := linked.Name(), result.User

	err := secrets.Replace(ctx, creds, result.Secrets, func(ctx context.Context) error {
		return db.Write(ctx, func(tx *sql.Tx) error {
			now := time.Now()

			_, execErr := tx.ExecContext(ctx, `
				INSERT INTO scrobble_links (service, username, linked) VALUES (?, ?, ?)
				ON CONFLICT (service) DO UPDATE
				SET username = excluded.username, linked = excluded.linked, refused = NULL`,
				service, user, now.Unix())
			if execErr != nil {
				return fmt.Errorf("record the link: %w", execErr)
			}

			return queue.Wake(ctx, tx, service, now)
		})
	})
	if err != nil {
		return fmt.Errorf("link %s: %w", service, err)
	}

	return nil
}
