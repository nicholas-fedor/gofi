// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Entry is one queued play.
type Entry struct {
	// At is when the play started.
	At time.Time
	// Service names where the play goes, which is a scrobbling service or a music server's source
	// key.
	Service string
	// Artist is the track artist, or "" when unknown.
	Artist string
	// Title is the track title.
	Title string
	// Album is the album, or "" when unknown.
	Album string
	// Ref identifies the track, as the service's own Ref for a server.
	Ref string
	// Length is the track's length, or 0 when unknown.
	Length time.Duration
	// ID identifies the play's row.
	ID int64
	// Revision is the revision of the track's source when it streamed the play.
	Revision int64
	// Attempts counts the failed submissions.
	Attempts int
}

// Queue is the scrobble queue in the database.
type Queue struct {
	// db is the database.
	db *store.Store
}

// Count counts the plays waiting for one service.
type Count struct {
	// Service names the service, or a music server's source key.
	Service string
	// Plays counts the plays.
	Plays int
}

// The retry policy.
const (
	// FirstRetry is how long a play waits after its first failed submission, a wait each failure
	// after doubles.
	FirstRetry = time.Minute
	// lastRetry is the longest wait between two submissions of a play.
	lastRetry = time.Hour
	// maxAge is how old a play may grow in the queue, the oldest play Last.fm takes.
	maxAge = 14 * 24 * time.Hour
)

// New returns the scrobble queue of a database.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - *Queue: the queue.
func New(db *store.Store) *Queue {
	return &Queue{db: db}
}

// Add queues a play, due at once.
//
// Parameters:
//   - ctx: bounds the write.
//   - play: the play, whose ID and attempts are not read.
//   - now: the current time.
//
// Returns:
//   - int64: the ID of the play's row.
//   - error: the write failure.
func (q *Queue) Add(ctx context.Context, play *Entry, now time.Time) (int64, error) {
	var id int64

	err := q.db.Write(ctx, func(tx *sql.Tx) error {
		inserted := tx.QueryRowContext(ctx, `
			INSERT INTO scrobble_queue (service, played_at, artist, title, album, length, ref, revision, next_try)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			play.Service, play.At.Unix(), play.Artist, play.Title, play.Album, play.Length.Milliseconds(),
			play.Ref, play.Revision, now.Unix())

		return inserted.Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("write scrobble queue: %w", err)
	}

	return id, nil
}

// Due returns the plays for service whose next try has come, the oldest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - service: where the plays go.
//   - now: the current time.
//   - limit: the most plays to return, which is the most one submission to the service takes.
//
// Returns:
//   - []Entry: up to limit plays.
//   - error: the query failure.
func (q *Queue) Due(ctx context.Context, service string, now time.Time, limit int) ([]Entry, error) {
	scan := func(rows *sql.Rows) (Entry, error) {
		var (
			at, length int64
			play       = Entry{
				At: time.Time{}, Service: service, Artist: "", Title: "", Album: "", Ref: "", Length: 0, ID: 0,
				Revision: 0, Attempts: 0,
			}
		)

		err := rows.Scan(&play.ID, &at, &play.Artist, &play.Title, &play.Album, &length, &play.Ref, &play.Revision,
			&play.Attempts)
		if err != nil {
			return Entry{}, fmt.Errorf("read queued play: %w", err)
		}

		play.At, play.Length = time.Unix(at, 0), time.Duration(length)*time.Millisecond

		return play, nil
	}

	plays, err := store.Rows(ctx, q.db.Read(), scan, `
		SELECT id, played_at, artist, title, album, length, ref, revision, attempts FROM scrobble_queue
		WHERE service = ? AND next_try <= ? ORDER BY played_at, id LIMIT ?`, service, now.Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	return plays, nil
}

// DueServices returns the services that have plays whose next try has come.
//
// Parameters:
//   - ctx: bounds the query.
//   - now: the current time.
//
// Returns:
//   - []string: the services, by name.
//   - error: the query failure.
func (q *Queue) DueServices(ctx context.Context, now time.Time) ([]string, error) {
	services, err := store.Rows(ctx, q.db.Read(), scanService,
		`SELECT DISTINCT service FROM scrobble_queue WHERE next_try <= ? ORDER BY service`, now.Unix())
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	return services, nil
}

// Expire drops the plays older than 14 days.
//
// Parameters:
//   - ctx: bounds the write.
//   - now: the current time.
//
// Returns:
//   - int64: how many plays were dropped.
//   - error: the write failure.
func (q *Queue) Expire(ctx context.Context, now time.Time) (int64, error) {
	var dropped int64

	err := q.db.Write(ctx, func(tx *sql.Tx) error {
		var err error

		dropped, err = store.Affected(ctx, tx, `DELETE FROM scrobble_queue WHERE played_at < ?`,
			now.Add(-maxAge).Unix())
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

// Next returns when the next queued play is due.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - [time.Time]: when the earliest next try comes.
//   - bool: whether any play is queued.
//   - error: the query failure.
func (q *Queue) Next(ctx context.Context) (time.Time, bool, error) {
	var due sql.NullInt64

	err := q.db.Read().QueryRowContext(ctx, `SELECT min(next_try) FROM scrobble_queue`).Scan(&due)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read scrobble queue: %w", err)
	}

	return time.Unix(due.Int64, 0), due.Valid, nil
}

// Remove deletes plays from the queue.
//
// Parameters:
//   - ctx: bounds the write.
//   - plays: the plays.
//
// Returns:
//   - error: the write failure.
func (q *Queue) Remove(ctx context.Context, plays []Entry) error {
	return q.each(ctx, plays, `DELETE FROM scrobble_queue WHERE id = ?`, func(*Entry) []any { return nil })
}

// Retry counts one more failed submission of each play and puts its next try off. The wait is a
// minute after the first failure and doubles with each one after, up to an hour.
//
// Parameters:
//   - ctx: bounds the write.
//   - plays: the plays.
//   - now: the current time.
//
// Returns:
//   - error: the write failure.
func (q *Queue) Retry(ctx context.Context, plays []Entry, now time.Time) error {
	return q.each(ctx, plays, `UPDATE scrobble_queue SET attempts = ?, next_try = ? WHERE id = ?`,
		func(play *Entry) []any {
			return []any{play.Attempts + 1, now.Add(backoff(play.Attempts + 1)).Unix()}
		})
}

// each runs a statement once for each play, in one transaction, with the play's arguments followed
// by its ID.
//
// Parameters:
//   - ctx: bounds the write.
//   - plays: the plays.
//   - statement: the SQL, whose last parameter is the play's ID.
//   - args: the play's other arguments.
//
// Returns:
//   - error: the write failure.
func (q *Queue) each(ctx context.Context, plays []Entry, statement string, args func(play *Entry) []any) error {
	if len(plays) == 0 {
		return nil
	}

	err := q.db.Write(ctx, func(tx *sql.Tx) error {
		for i := range plays {
			_, err := tx.ExecContext(ctx, statement, append(args(&plays[i]), plays[i].ID)...)
			if err != nil {
				return fmt.Errorf("update scrobble %d: %w", plays[i].ID, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("write scrobble queue: %w", err)
	}

	return nil
}

// Counts returns how many plays wait for each service.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - []Count: each service with plays waiting, and how many.
//   - error: the query failure.
func Counts(ctx context.Context, db *store.Store) ([]Count, error) {
	counts, err := store.Rows(ctx, db.Read(), scanCount,
		`SELECT service, count(*) FROM scrobble_queue GROUP BY service`)
	if err != nil {
		return nil, fmt.Errorf("read scrobble queue: %w", err)
	}

	return counts, nil
}

// Forget drops the plays waiting for a service, within the caller's transaction, so they go with
// the rest of its change.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the caller's transaction.
//   - service: the service.
//
// Returns:
//   - error: the write failure.
func Forget(ctx context.Context, tx *sql.Tx, service string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM scrobble_queue WHERE service = ?`, service)
	if err != nil {
		return fmt.Errorf("drop %s plays: %w", service, err)
	}

	return nil
}

// Wake makes the plays waiting for a service due at a time, within the caller's transaction, so
// they go with the rest of its change.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the caller's transaction.
//   - service: the service.
//   - at: when the plays fall due.
//
// Returns:
//   - error: the write failure.
func Wake(ctx context.Context, tx *sql.Tx, service string, at time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE scrobble_queue SET next_try = ? WHERE service = ?`, at.Unix(), service)
	if err != nil {
		return fmt.Errorf("send the waiting plays: %w", err)
	}

	return nil
}

// scanService reads one service name.
//
// Parameters:
//   - rows: the rows, selected with the service column alone.
//
// Returns:
//   - string: the service name.
//   - error: the scan failure.
func scanService(rows *sql.Rows) (string, error) {
	var service string

	err := rows.Scan(&service)
	if err != nil {
		return "", fmt.Errorf("read queued service: %w", err)
	}

	return service, nil
}

// scanCount reads one service's count.
//
// Parameters:
//   - rows: the rows, at a row of a service and its count.
//
// Returns:
//   - Count: the count.
//   - error: the read failure.
func scanCount(rows *sql.Rows) (Count, error) {
	var each Count

	err := rows.Scan(&each.Service, &each.Plays)
	if err != nil {
		return Count{}, fmt.Errorf("read queued plays: %w", err)
	}

	return each, nil
}

// backoff returns how long a play waits after its nth failed submission.
//
// Parameters:
//   - attempts: how many submissions failed, from 1.
//
// Returns:
//   - [time.Duration]: the wait, from a minute doubling up to an hour.
func backoff(attempts int) time.Duration {
	wait := FirstRetry

	for range attempts - 1 {
		wait *= 2
		if wait >= lastRetry {
			return lastRetry
		}
	}

	return wait
}
