// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// entryColumns lists the columns of an entry row, in the order a scan reads them.
const entryColumns = `position, ` + store.TrackColumns + `, track_count, added`

// entryInsert writes one entry.
const entryInsert = `INSERT INTO playlist_entries (playlist_id, ` + entryColumns + `)
	VALUES (?, ?, ` + store.TrackValues + `, ?, ?)`

// Entries returns one page of the entries of the playlist whose ID is id, in playlist order. Each
// comes with whether it can still play. Its item has the playlist as the list it is queued from,
// which is the playlist's [Origin]. A page shorter than its limit ends the listing, and an offset
// at or past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - id: the playlist's ID.
//   - query: the page to return. A limit of 0 or less returns every entry from the offset.
//
// Returns:
//   - catalog.Page[Entry]: the entries, with the playlist's count as the total.
//   - error: [ErrNoPlaylist], or the query or check failure.
func (l *Library) Entries(ctx context.Context, id int64, query catalog.ListQuery) (catalog.Page[Entry], error) {
	playlist, err := l.playlist(ctx, id)
	if err != nil {
		return catalog.Page[Entry]{}, err
	}

	limit := query.Limit
	if limit <= 0 {
		limit = math.MaxInt32
	}

	entries, err := l.read(ctx, `WHERE playlist_id = ? ORDER BY position LIMIT ? OFFSET ?`, id, limit,
		max(query.Offset, 0))
	if err != nil {
		return catalog.Page[Entry]{}, err
	}

	err = l.mark(ctx, entries)
	if err != nil {
		return catalog.Page[Entry]{}, err
	}

	from := Origin(id)
	for i := range entries {
		entries[i].Item.From = from
	}

	return catalog.Page[Entry]{Items: entries, Total: playlist.Count}, nil
}

// Origin names one of gofi's own playlists as the list its items are queued from: the gofi
// source and the playlist's ID.
//
// Parameters:
//   - id: the playlist's ID.
//
// Returns:
//   - catalog.Origin: the origin.
func Origin(id int64) catalog.Origin {
	return catalog.Origin{Source: source.PlaylistsKey, Ref: strconv.FormatInt(id, 10)}
}

// Items returns the items that play the playlist whose ID is id, in playlist order. Each is under
// its own source and ref, as the queue plays it. Each has the playlist as the list it is queued
// from. Entries that cannot play, such as those of a removed server, are left out and counted.
//
// Parameters:
//   - ctx: bounds the query and the check.
//   - id: the playlist's ID.
//
// Returns:
//   - []queue.Item: the items, which may be none.
//   - int: how many entries were left out.
//   - error: [ErrNoPlaylist], or the query or check failure.
func (l *Library) Items(ctx context.Context, id int64) ([]queue.Item, int, error) {
	page, err := l.Entries(ctx, id, catalog.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return nil, 0, err
	}

	items := make([]queue.Item, 0, len(page.Items))

	for i := range page.Items {
		if page.Items[i].Availability == availability.Available {
			items = append(items, page.Items[i].Item)
		}
	}

	return items, len(page.Items) - len(items), nil
}

// mark sets whether each entry can still play.
//
// Parameters:
//   - ctx: bounds the check.
//   - entries: the entries.
//
// Returns:
//   - error: the check failure.
func (l *Library) mark(ctx context.Context, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}

	items := make([]queue.Item, 0, len(entries))
	for i := range entries {
		items = append(items, entries[i].Item)
	}

	found, err := l.checker.Check(ctx, items)
	if err != nil {
		return fmt.Errorf("check entries: %w", err)
	}

	for i := range entries {
		entries[i].Availability = availability.SourceGone
		if i < len(found) {
			entries[i].Availability = found[i]
		}
	}

	return nil
}

// read returns the entries a filter selects.
//
// Parameters:
//   - ctx: bounds the query.
//   - where: the WHERE, ORDER and LIMIT clauses on the entries.
//   - args: their arguments.
//
// Returns:
//   - []Entry: the entries, each marked available.
//   - error: the query failure.
func (l *Library) read(ctx context.Context, where string, args ...any) ([]Entry, error) {
	entries, err := store.Rows(ctx, l.db.Read(), scanEntry,
		`SELECT `+entryColumns+` FROM playlist_entries `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}

	return entries, nil
}

// insertEntry writes one entry.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the transaction.
//   - id: the playlist's ID.
//   - pos: the entry's position.
//   - item: the entry's item.
//   - addedSec: when it is added, in Unix seconds.
//
// Returns:
//   - error: the write failure.
func insertEntry(ctx context.Context, tx *sql.Tx, id int64, pos int, item *queue.Item, addedSec int64) error {
	args := append(append([]any{id, pos}, store.TrackArgs(&item.Track)...), item.TrackCount, addedSec)

	_, err := tx.ExecContext(ctx, entryInsert, args...)
	if err != nil {
		return fmt.Errorf("insert entry: %w", err)
	}

	return nil
}

// scanEntry reads one entry row.
//
// Parameters:
//   - rows: the rows, at a row of a playlist entries query.
//
// Returns:
//   - Entry: the entry, marked available.
//   - error: the scan failure.
func scanEntry(rows *sql.Rows) (Entry, error) {
	var (
		entry Entry
		added int64
	)

	track := store.ScanTrack(&entry.Item.Track)

	err := rows.Scan(append(append([]any{&entry.Position}, track.Dest()...), &entry.Item.TrackCount, &added)...)
	if err != nil {
		return Entry{}, fmt.Errorf("read entry: %w", err)
	}

	track.Finish()

	entry.Added = time.Unix(added, 0)

	return entry, nil
}
