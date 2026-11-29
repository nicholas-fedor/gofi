// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/refusal"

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
	Item queue.Item
	// Position is the entry's place in the playlist, from 0.
	Position int
	// Availability tells whether the entry can still play.
	Availability availability.Availability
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
	// changed hears of each change the library makes.
	changed func()
	// saved reads the queue an add of the current item or the queue takes from.
	saved func(ctx context.Context) (queue.Saved, error)
	// most is the most entries a playlist holds.
	most int
}

// Limits of a playlist.
const (
	// maxName is the longest playlist name, in characters.
	maxName = 100
	// maxEntries is the most entries a playlist holds.
	maxEntries = 100_000
)

// The playlists' refusals, each the caller's mistake.
var (
	// ErrBadName is returned for an empty or overlong name, or one with control characters.
	ErrBadName = refusal.New("playlist names must be 1 to 100 characters, without control characters")
	// ErrExists is returned for a name another playlist has, in any case.
	ErrExists = refusal.New("a playlist with that name already exists")
	// ErrNoPlaylist is returned for a name or ID no playlist has.
	ErrNoPlaylist = refusal.New("no playlist with that name")
	// ErrChanged is returned for a delete of a playlist whose entries changed after the user was
	// asked about it.
	ErrChanged = refusal.New("the playlist changed after the question, so it was kept")
	// ErrNoEntry is returned for a position outside the playlist.
	ErrNoEntry = refusal.New("no entry at that position")
	// ErrNothingToAdd is returned for an add of no items.
	ErrNothingToAdd = refusal.New("nothing to add")
	// ErrNotKept is returned for an add whose every item is one a playlist does not keep, such as a
	// radio station. A radio station's ref is its stream's address.
	ErrNotKept = refusal.New("radio stations are not kept in playlists")
	// ErrFull is returned for an add past the most entries a playlist holds.
	ErrFull = refusal.New("a playlist holds at most 100000 entries")
	// ErrNothingToPlay is returned for a playlist with no entry that can play.
	ErrNothingToPlay = refusal.New("nothing in the playlist can play")
)

// NewLibrary returns a library of the playlists in db, which tells which entries can still play
// from what db records and the local files.
//
// [Library.AddPicked] takes its items from the queue saved reads. The running gofi passes its
// controller's queue, and a command that runs without it passes the saved queue.
//
// Parameters:
//   - db: the database.
//   - saved: reads the queue an add of the current item or the queue takes from.
//
// Returns:
//   - *Library: the library.
func NewLibrary(db *store.Store, saved func(ctx context.Context) (queue.Saved, error)) *Library {
	return &Library{
		db: db, checker: availability.New(db, os.Stat), now: time.Now, changed: func() {}, saved: saved,
		most: maxEntries,
	}
}

// Check tells which of a set of items can still play, as the library tells it of its entries. So a
// list of items kept elsewhere, such as the plays of the history, shows the same.
//
// Parameters:
//   - ctx: bounds the check.
//   - items: the items.
//
// Returns:
//   - []availability.Availability: one per item.
//   - error: the check failure.
func (l *Library) Check(ctx context.Context, items []queue.Item) ([]availability.Availability, error) {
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
	found, err := l.query(ctx, `WHERE p.name_key = ?`, ``, foldKey(Clean(name)))
	if err != nil {
		return Playlist{}, err
	}

	if len(found) == 0 {
		return Playlist{}, fmt.Errorf("%w: %s", ErrNoPlaylist, Clean(name))
	}

	return found[0], nil
}

// List returns every playlist in an order, one of [Sorts].
//
// Parameters:
//   - ctx: bounds the query.
//   - order: the order, such as [DefaultSort].
//
// Returns:
//   - []Playlist: the playlists, with their counts and durations.
//   - error: [catalog.ErrUnsupportedSort] for an order outside [Sorts], or the query failure.
func (l *Library) List(ctx context.Context, order catalog.PlaylistSort) ([]Playlist, error) {
	by, err := orderBy(order)
	if err != nil {
		return nil, err
	}

	return l.query(ctx, ``, `ORDER BY `+by)
}

// OnChange names what hears of each change the library makes, such as the TUI. The TUI lists the
// playlists again. It is set before the library is used, and a library given none tells nothing.
//
// Parameters:
//   - changed: hears of each change.
func (l *Library) OnChange(changed func()) {
	l.changed = changed
}

// UseChecker replaces how the library tells which entries can still play, such as with a check
// that also asks which sources the running gofi registered.
//
// Parameters:
//   - checker: the check.
func (l *Library) UseChecker(checker Checker) {
	l.checker = checker
}

// playlist returns the playlist whose ID is id.
//
// Parameters:
//   - ctx: bounds the query.
//   - id: the playlist's ID.
//
// Returns:
//   - Playlist: the playlist, with its count and duration.
//   - error: [ErrNoPlaylist], or the query failure.
func (l *Library) playlist(ctx context.Context, id int64) (Playlist, error) {
	found, err := l.query(ctx, `WHERE p.id = ?`, ``, id)
	if err != nil {
		return Playlist{}, err
	}

	if len(found) == 0 {
		return Playlist{}, fmt.Errorf("%w: ID %d", ErrNoPlaylist, id)
	}

	return found[0], nil
}

// query reads the playlists a filter selects through the read pool, in an order.
//
// Each comes with its count and duration.
//
// Parameters:
//   - ctx: bounds the query.
//   - where: the WHERE clause on the playlists table p, or "" for every playlist.
//   - order: the ORDER BY clause over p and its entries e, or "" for a filter that selects one
//     playlist.
//   - args: the WHERE clause's arguments.
//
// Returns:
//   - []Playlist: the playlists.
//   - error: the query failure.
func (l *Library) query(ctx context.Context, where, order string, args ...any) ([]Playlist, error) {
	return summaries(ctx, l.db.Read(), where, order, args...)
}

// summaries reads the playlists a filter selects, in an order.
//
// Each comes with its count and duration.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the read pool, or the transaction of a change.
//   - where: the WHERE clause on the playlists table p, or "" for every playlist.
//   - order: the ORDER BY clause over p and its entries e, or "" for a filter that selects one
//     playlist.
//   - args: the WHERE clause's arguments.
//
// Returns:
//   - []Playlist: the playlists.
//   - error: the query failure.
func summaries(ctx context.Context, db store.Querier, where, order string, args ...any) ([]Playlist, error) {
	found, err := store.Rows(ctx, db, scanPlaylist, `
		SELECT p.id, p.name, p.created, p.updated, count(e.id), coalesce(sum(e.duration_ms), 0)
		FROM playlists p LEFT JOIN playlist_entries e ON e.playlist_id = p.id `+where+`
		GROUP BY p.id `+order, args...)
	if err != nil {
		return nil, fmt.Errorf("list playlists: %w", err)
	}

	return found, nil
}

// scanPlaylist reads one row of a playlists query.
//
// Parameters:
//   - rows: the rows, at the row to read: a playlist's ID, name, created and updated times,
//     entry count and duration in milliseconds.
//
// Returns:
//   - Playlist: the playlist.
//   - error: the scan failure.
func scanPlaylist(rows *sql.Rows) (Playlist, error) {
	var (
		playlist          Playlist
		created, updated  int64
		durationMS, count int64
	)

	err := rows.Scan(&playlist.ID, &playlist.Name, &created, &updated, &count, &durationMS)
	if err != nil {
		return Playlist{}, fmt.Errorf("read playlist: %w", err)
	}

	playlist.Created, playlist.Updated = time.Unix(created, 0), time.Unix(updated, 0)
	playlist.Count = int(count)
	// The entries' lengths can add up past the longest Duration, which the length then is.
	playlist.Duration, _ = audio.FrameTime(durationMS, int(time.Second/time.Millisecond))

	return playlist, nil
}

// checkName refuses a name no playlist may take.
//
// Parameters:
//   - name: the cleaned name.
//
// Returns:
//   - error: [ErrBadName] for an empty or overlong name, or one with control characters, or nil.
func checkName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > maxName || !utf8.ValidString(name) {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}

	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}

	return nil
}

// Clean returns a name as a playlist keeps it, with its words joined by single spaces. The CLI
// joins the words of a name the same way.
//
// Parameters:
//   - name: the name as given.
//
// Returns:
//   - string: the name without leading, trailing or repeated white space.
func Clean(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

// foldKey returns the form of a name that two names differing only in case share, as
// [strings.EqualFold] compares them. Each letter becomes the least rune of its case-folding orbit.
// So Ä and ä share a key, and so do K and the Kelvin sign.
//
// Parameters:
//   - name: the cleaned name.
//
// Returns:
//   - string: the key.
func foldKey(name string) string {
	runes := []rune(name)
	for i, r := range runes {
		runes[i] = leastFold(r)
	}

	return string(runes)
}

// leastFold returns the least rune of a rune's case-folding orbit.
//
// Parameters:
//   - r: the rune.
//
// Returns:
//   - rune: the least rune that [unicode.SimpleFold] reaches from r, which may be r.
func leastFold(r rune) rune {
	least := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		least = min(least, next)
	}

	return least
}
