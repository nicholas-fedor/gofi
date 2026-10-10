// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// row is one queued play.
type row struct {
	// at is when the play started.
	at time.Time
	// service names where the play goes.
	service string
	// track is the play's track, with the service's own Ref for a server.
	track Track
	// id identifies the row.
	id int64
	// attempts counts the failed submissions.
	attempts int
}

// queue is the scrobble queue in the database.
type queue struct {
	// db is the database.
	db *store.Store
}

// The retry policy.
const (
	// firstRetry is how long a play waits after its first failed submission. Each failure after
	// doubles the wait.
	firstRetry = time.Minute
	// lastRetry is the longest wait between two submissions of a play.
	lastRetry = time.Hour
	// maxAge is how old a play may grow in the queue, the oldest play Last.fm takes.
	maxAge = 14 * 24 * time.Hour
	// batchSize is the most plays one submission sends, the most Last.fm takes at once.
	batchSize = 50
)

// add queues a play for service, due at once.
//
// Parameters:
//   - ctx: bounds the write.
//   - service: where the play goes.
//   - ev: the play's count event.
//   - now: the current time.
//
// Returns:
//   - error: the write failure.
func (q *queue) add(ctx context.Context, service string, ev *event, now time.Time) error {
	return q.write(ctx, `
		INSERT INTO scrobble_queue (service, played_at, artist, title, album, length, ref, next_try)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		service, ev.at.Unix(), ev.track.Artist, ev.track.Title, ev.track.Album, ev.track.Length.Milliseconds(),
		ev.track.Ref, now.Unix())
}

// due returns the plays for service whose next try has come, the oldest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - service: where the plays go.
//   - now: the current time.
//
// Returns:
//   - []row: up to [batchSize] plays.
//   - error: the query failure.
func (q *queue) due(ctx context.Context, service string, now time.Time) ([]row, error) {
	rows, err := q.db.Read().QueryContext(ctx, `
		SELECT id, played_at, artist, title, album, length, ref, attempts FROM scrobble_queue
		WHERE service = ? AND next_try <= ? ORDER BY played_at, id LIMIT ?`, service, now.Unix(), batchSize)
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var plays []row

	for rows.Next() {
		var (
			at, length int64
			play       = row{at: time.Time{}, track: Track{}, service: service, id: 0, attempts: 0}
		)

		err = rows.Scan(&play.id, &at, &play.track.Artist, &play.track.Title, &play.track.Album, &length,
			&play.track.Ref, &play.attempts)
		if err != nil {
			return nil, fmt.Errorf("read scrobble queue: %w", err)
		}

		play.at, play.track.Length = time.Unix(at, 0), time.Duration(length)*time.Millisecond
		plays = append(plays, play)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	return plays, nil
}

// dueServices returns the services that have plays whose next try has come.
//
// Parameters:
//   - ctx: bounds the query.
//   - now: the current time.
//
// Returns:
//   - []string: the services, by name.
//   - error: the query failure.
func (q *queue) dueServices(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := q.db.Read().QueryContext(ctx,
		`SELECT DISTINCT service FROM scrobble_queue WHERE next_try <= ? ORDER BY service`, now.Unix())
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var services []string

	for rows.Next() {
		var service string

		err = rows.Scan(&service)
		if err != nil {
			return nil, fmt.Errorf("read scrobble queue: %w", err)
		}

		services = append(services, service)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	return services, nil
}

// each runs a statement once for each play, in one transaction, with the play's arguments
// followed by its ID.
//
// Parameters:
//   - ctx: bounds the write.
//   - plays: the plays.
//   - statement: the SQL, whose last parameter is the play's ID.
//   - args: the play's other arguments.
//
// Returns:
//   - error: the write failure.
func (q *queue) each(ctx context.Context, plays []row, statement string, args func(play *row) []any) error {
	if len(plays) == 0 {
		return nil
	}

	err := q.db.Write(ctx, func(tx *sql.Tx) error {
		for i := range plays {
			_, err := tx.ExecContext(ctx, statement, append(args(&plays[i]), plays[i].id)...)
			if err != nil {
				return fmt.Errorf("update scrobble %d: %w", plays[i].id, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("write scrobble queue: %w", err)
	}

	return nil
}

// expire drops the plays older than [maxAge].
//
// Parameters:
//   - ctx: bounds the write.
//   - now: the current time.
//
// Returns:
//   - int64: how many plays were dropped.
//   - error: the write failure.
func (q *queue) expire(ctx context.Context, now time.Time) (int64, error) {
	var dropped int64

	err := q.db.Write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `DELETE FROM scrobble_queue WHERE played_at < ?`,
			now.Add(-maxAge).Unix())
		if err != nil {
			return fmt.Errorf("expire scrobbles: %w", err)
		}

		dropped, err = result.RowsAffected()
		if err != nil {
			return fmt.Errorf("expire scrobbles: %w", err)
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("write scrobble queue: %w", err)
	}

	return dropped, nil
}

// next returns when the next queued play is due.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - [time.Time]: when the earliest next try comes.
//   - bool: whether any play is queued.
//   - error: the query failure.
func (q *queue) next(ctx context.Context) (time.Time, bool, error) {
	var due sql.NullInt64

	err := q.db.Read().QueryRowContext(ctx, `SELECT min(next_try) FROM scrobble_queue`).Scan(&due)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read scrobble queue: %w", err)
	}

	return time.Unix(due.Int64, 0), due.Valid, nil
}

// remove deletes plays from the queue.
//
// Parameters:
//   - ctx: bounds the write.
//   - plays: the plays.
//
// Returns:
//   - error: the write failure.
func (q *queue) remove(ctx context.Context, plays []row) error {
	return q.each(ctx, plays, `DELETE FROM scrobble_queue WHERE id = ?`, func(*row) []any { return nil })
}

// retry counts one more failed submission of each play and puts its next try off: a minute
// after the first failure, doubling with each one after, up to an hour.
//
// Parameters:
//   - ctx: bounds the write.
//   - plays: the plays.
//   - now: the current time.
//
// Returns:
//   - error: the write failure.
func (q *queue) retry(ctx context.Context, plays []row, now time.Time) error {
	return q.each(ctx, plays, `UPDATE scrobble_queue SET attempts = ?, next_try = ? WHERE id = ?`,
		func(play *row) []any {
			return []any{play.attempts + 1, now.Add(backoff(play.attempts + 1)).Unix()}
		})
}

// write runs one statement in a write transaction.
//
// Parameters:
//   - ctx: bounds the write.
//   - statement: the SQL.
//   - args: its arguments.
//
// Returns:
//   - error: the write failure.
func (q *queue) write(ctx context.Context, statement string, args ...any) error {
	err := q.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, statement, args...)

		return err //nolint:wrapcheck // The caller wraps it once.
	})
	if err != nil {
		return fmt.Errorf("write scrobble queue: %w", err)
	}

	return nil
}

// backoff returns how long a play waits after its nth failed submission.
//
// Parameters:
//   - attempts: how many submissions failed, from 1.
//
// Returns:
//   - [time.Duration]: the wait, from [firstRetry] doubling up to [lastRetry].
func backoff(attempts int) time.Duration {
	wait := firstRetry

	for range attempts - 1 {
		wait *= 2
		if wait >= lastRetry {
			return lastRetry
		}
	}

	return wait
}
