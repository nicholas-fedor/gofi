// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Playlist is one of gofi's own playlists.
type Playlist struct {
	// Created is when the playlist was created.
	Created time.Time
	// Updated is when the playlist or its entries last changed.
	Updated time.Time
	// Name is what the user calls the playlist, unique without case.
	Name string
	// ID identifies the playlist. It is never given to another playlist.
	ID int64
	// Count is how many entries the playlist holds, available or not.
	Count int
	// Duration is the total length of the entries whose length is known.
	Duration time.Duration
}

// Entry is one entry of a playlist.
type Entry struct {
	// Added is when the entry was added.
	Added time.Time
	// Item is the entry as the queue plays it, under its own source and ref.
	Item playback.Item
	// Position is the entry's place in the playlist, from 0.
	Position int
	// Availability tells whether the entry can still play.
	Availability Availability
}

// Library keeps the playlists of a database. The running gofi holds one, and so does a command
// that runs without it, under the instance lock.
type Library struct {
	// db is the database.
	db *store.Store
	// checker tells which entries can still play.
	checker Checker
	// now tells the time of a change.
	now func() time.Time
	// most is the most entries a playlist holds.
	most int
}

// querier runs queries, as the read pool and a write transaction do.
type querier interface {
	// QueryContext runs a query, as [sql.DB.QueryContext] does.
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// SourceName names gofi's own playlists as a source, beside the sources that play their entries.
// No account may take it, as [accounts.CheckName] refuses.
const SourceName = accounts.PlaylistsName

// Limits of a playlist.
const (
	// maxName is the longest playlist name, in characters.
	maxName = 100
	// maxEntries is the most entries a playlist holds.
	maxEntries = 100_000
)

var (
	// ErrBadName is returned for an empty or overlong name, or one with control characters.
	ErrBadName = errors.New("playlist names must be 1 to 100 characters, without control characters")
	// ErrExists is returned for a name another playlist has, in any case.
	ErrExists = errors.New("a playlist with that name already exists")
	// ErrNoPlaylist is returned for a name or ID no playlist has.
	ErrNoPlaylist = errors.New("no playlist with that name")
	// ErrNoEntry is returned for a position outside the playlist.
	ErrNoEntry = errors.New("no entry at that position")
	// ErrNothingToAdd is returned for an add of no items.
	ErrNothingToAdd = errors.New("nothing to add")
	// ErrNotKept is returned for an add whose every item is one a playlist does not keep, such as
	// a radio station, whose ref is its stream's address.
	ErrNotKept = errors.New("radio stations are not kept in playlists")
	// ErrFull is returned for an add past the most entries a playlist holds.
	ErrFull = errors.New("a playlist holds at most 100000 entries")
	// ErrNothingToPlay is returned for a playlist with no entry that can play.
	ErrNothingToPlay = errors.New("nothing in the playlist can play")
)

// NewLibrary returns a library of the playlists in db, which tells which entries can still play
// from what db records and the local files.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - *Library: the library.
func NewLibrary(db *store.Store) *Library {
	return &Library{db: db, checker: NewChecker(db, os.Stat), now: time.Now, most: maxEntries}
}

// Check tells which of a set of items can still play, as the library tells it of its entries, so
// a list of items kept elsewhere, such as the plays of the history, shows the same.
//
// Parameters:
//   - ctx: bounds the check.
//   - items: the items.
//
// Returns:
//   - []Availability: one per item.
//   - error: the check failure.
func (l *Library) Check(ctx context.Context, items []playback.Item) ([]Availability, error) {
	found, err := l.checker.Check(ctx, items)
	if err != nil {
		return nil, fmt.Errorf("check items: %w", err)
	}

	return found, nil
}

// Find returns the playlist named name, in any case.
//
// Parameters:
//   - ctx: bounds the query.
//   - name: the name, whose words are joined by single spaces as [Library.Create] keeps them.
//
// Returns:
//   - Playlist: the playlist, with its count and duration.
//   - error: [ErrNoPlaylist], or the query failure.
func (l *Library) Find(ctx context.Context, name string) (Playlist, error) {
	found, err := l.query(ctx, `WHERE p.name_key = ?`, foldKey(cleanName(name)))
	if err != nil {
		return Playlist{}, err
	}

	if len(found) == 0 {
		return Playlist{}, fmt.Errorf("%w: %s", ErrNoPlaylist, cleanName(name))
	}

	return found[0], nil
}

// List returns every playlist, by name without case.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []Playlist: the playlists, with their counts and durations.
//   - error: the query failure.
func (l *Library) List(ctx context.Context) ([]Playlist, error) {
	return l.query(ctx, ``)
}

// Playlist returns the playlist whose ID is id.
//
// Parameters:
//   - ctx: bounds the query.
//   - id: the playlist's ID.
//
// Returns:
//   - Playlist: the playlist, with its count and duration.
//   - error: [ErrNoPlaylist], or the query failure.
func (l *Library) Playlist(ctx context.Context, id int64) (Playlist, error) {
	found, err := l.query(ctx, `WHERE p.id = ?`, id)
	if err != nil {
		return Playlist{}, err
	}

	if len(found) == 0 {
		return Playlist{}, fmt.Errorf("%w: ID %d", ErrNoPlaylist, id)
	}

	return found[0], nil
}

// UseChecker replaces how the library tells which entries can still play, such as with a check
// that also asks which sources the running gofi registered.
//
// Parameters:
//   - checker: the check.
func (l *Library) UseChecker(checker Checker) {
	l.checker = checker
}

// query reads the playlists a filter selects, as [summaries] does, through the read pool.
//
// Parameters:
//   - ctx: bounds the query.
//   - where: the WHERE clause on the playlists table p, or "" for every playlist.
//   - args: the clause's arguments.
//
// Returns:
//   - []Playlist: the playlists.
//   - error: the query failure.
func (l *Library) query(ctx context.Context, where string, args ...any) ([]Playlist, error) {
	return summaries(ctx, l.db.Read(), where, args...)
}

// summaries reads the playlists a filter selects, by name without case, with their counts and
// durations.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the read pool, or the transaction of a change.
//   - where: the WHERE clause on the playlists table p, or "" for every playlist.
//   - args: the clause's arguments.
//
// Returns:
//   - []Playlist: the playlists.
//   - error: the query failure.
func summaries(ctx context.Context, db querier, where string, args ...any) ([]Playlist, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.id, p.name, p.created, p.updated, count(e.id), coalesce(sum(e.duration_ms), 0)
		FROM playlists p LEFT JOIN playlist_entries e ON e.playlist_id = p.id `+where+`
		GROUP BY p.id ORDER BY p.name_key, p.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list playlists: %w", err)
	}

	defer rows.Close()

	found, err := scanPlaylists(rows)
	if err != nil {
		return nil, fmt.Errorf("list playlists: %w", err)
	}

	return found, nil
}

// scanPlaylists reads the rows of a playlists query.
//
// Parameters:
//   - rows: the rows, with the columns query selects.
//
// Returns:
//   - []Playlist: the playlists.
//   - error: the scan failure.
func scanPlaylists(rows *sql.Rows) ([]Playlist, error) {
	var found []Playlist

	for rows.Next() {
		var (
			playlist          Playlist
			created, updated  int64
			durationMS, count int64
		)

		err := rows.Scan(&playlist.ID, &playlist.Name, &created, &updated, &count, &durationMS)
		if err != nil {
			return nil, fmt.Errorf("read playlist: %w", err)
		}

		playlist.Created, playlist.Updated = time.Unix(created, 0), time.Unix(updated, 0)
		playlist.Count, playlist.Duration = int(count), time.Duration(durationMS)*time.Millisecond
		found = append(found, playlist)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read playlists: %w", err)
	}

	return found, nil
}
