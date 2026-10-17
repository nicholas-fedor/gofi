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

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// entryColumns lists the entry columns scanEntries reads, in order.
const entryColumns = `position, source, ref, title, artist, album, album_ref, year, duration_ms, codec,
	bit_depth, sample_rate, bitrate, disc, track_number, track_count, track_gain, track_peak, album_gain,
	album_peak, added`

// Entries returns one page of the entries of the playlist whose ID is id, in playlist order,
// each with whether it can still play, and with its item naming the playlist as where it is
// queued from, as [Origin] names it. A page shorter than its limit ends the listing, and an
// offset at or past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - id: the playlist's ID.
//   - query: the page to return. A limit of 0 or less returns every entry from the offset.
//
// Returns:
//   - sources.Page[Entry]: the entries, with the playlist's count as the total.
//   - error: [ErrNoPlaylist], or the query or check failure.
func (l *Library) Entries(ctx context.Context, id int64, query sources.ListQuery) (sources.Page[Entry], error) {
	playlist, err := l.Playlist(ctx, id)
	if err != nil {
		return sources.Page[Entry]{}, err
	}

	limit := query.Limit
	if limit <= 0 {
		limit = math.MaxInt32
	}

	entries, err := l.read(ctx, `WHERE playlist_id = ? ORDER BY position LIMIT ? OFFSET ?`, id, limit,
		max(query.Offset, 0))
	if err != nil {
		return sources.Page[Entry]{}, err
	}

	err = l.mark(ctx, entries)
	if err != nil {
		return sources.Page[Entry]{}, err
	}

	from := Origin(id)
	for i := range entries {
		entries[i].Item.From = from
	}

	return sources.Page[Entry]{Items: entries, Total: playlist.Count}, nil
}

// Origin names one of gofi's own playlists as the list its items are queued from: the gofi
// source and the playlist's ID.
//
// Parameters:
//   - id: the playlist's ID.
//
// Returns:
//   - playback.Origin: the origin.
func Origin(id int64) playback.Origin {
	return playback.Origin{Source: sources.PlaylistsKey, Ref: strconv.FormatInt(id, 10)}
}

// Items returns the items that play the playlist whose ID is id, in playlist order, each under
// its own source and ref and naming the playlist as where it is queued from, as the queue plays
// it. Entries that cannot play, such as those of a
// removed server, are left out and counted.
//
// Parameters:
//   - ctx: bounds the query and the check.
//   - id: the playlist's ID.
//
// Returns:
//   - []playback.Item: the items, which may be none.
//   - int: how many entries were left out.
//   - error: [ErrNoPlaylist], or the query or check failure.
func (l *Library) Items(ctx context.Context, id int64) ([]playback.Item, int, error) {
	page, err := l.Entries(ctx, id, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return nil, 0, err
	}

	items := make([]playback.Item, 0, len(page.Items))

	for i := range page.Items {
		if page.Items[i].Availability == Available {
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

	items := make([]playback.Item, 0, len(entries))
	for i := range entries {
		items = append(items, entries[i].Item)
	}

	found, err := l.checker.Check(ctx, items)
	if err != nil {
		return fmt.Errorf("check entries: %w", err)
	}

	for i := range entries {
		entries[i].Availability = SourceGone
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
	rows, err := l.db.Read().QueryContext(ctx, `SELECT `+entryColumns+` FROM playlist_entries `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}

	defer rows.Close()

	var entries []Entry

	for rows.Next() {
		entry, scanErr := scanEntry(rows)
		if scanErr != nil {
			return nil, scanErr
		}

		entries = append(entries, entry)
	}

	err = rows.Err()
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
func insertEntry(ctx context.Context, tx *sql.Tx, id int64, pos int, item *playback.Item, addedSec int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO playlist_entries (playlist_id, `+entryColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, pos, item.Source, []byte(item.Ref), item.Title, item.Artist, item.Album, item.AlbumRef, item.Year,
		item.Duration.Milliseconds(), item.Format.Codec, item.Format.BitDepth, item.Format.SampleRate,
		item.Format.Bitrate, item.Disc, item.Number, item.TrackCount,
		nullFloat(item.Gain.TrackGain, item.Gain.TrackGainKnown),
		nullFloat(item.Gain.TrackPeak, item.Gain.TrackPeakKnown),
		nullFloat(item.Gain.AlbumGain, item.Gain.AlbumGainKnown),
		nullFloat(item.Gain.AlbumPeak, item.Gain.AlbumPeakKnown), addedSec)
	if err != nil {
		return fmt.Errorf("insert entry: %w", err)
	}

	return nil
}

// scanEntry reads one entry row.
//
// Parameters:
//   - rows: the rows, at a row with [entryColumns].
//
// Returns:
//   - Entry: the entry, marked available.
//   - error: the scan failure.
func scanEntry(rows *sql.Rows) (Entry, error) {
	var (
		entry             Entry
		ref               []byte
		durationMS, added int64
		gain              [4]sql.NullFloat64
	)

	item := &entry.Item

	err := rows.Scan(&entry.Position, &item.Source, &ref, &item.Title, &item.Artist, &item.Album, &item.AlbumRef,
		&item.Year, &durationMS, &item.Format.Codec, &item.Format.BitDepth, &item.Format.SampleRate,
		&item.Format.Bitrate, &item.Disc, &item.Number, &item.TrackCount, &gain[0], &gain[1], &gain[2], &gain[3],
		&added)
	if err != nil {
		return Entry{}, fmt.Errorf("read entry: %w", err)
	}

	item.Ref = string(ref)
	item.Duration = time.Duration(durationMS) * time.Millisecond
	item.Gain = playback.NewGain(nullable(gain[0]), nullable(gain[1]), nullable(gain[2]), nullable(gain[3]))
	entry.Added = time.Unix(added, 0)

	return entry, nil
}

// nullFloat returns a value for a nullable column.
//
// Parameters:
//   - value: the value.
//   - known: whether the value is known.
//
// Returns:
//   - [sql.NullFloat64]: value, or NULL when it is not known.
func nullFloat(value float64, known bool) sql.NullFloat64 {
	return sql.NullFloat64{Float64: value, Valid: known}
}

// nullable returns a nullable column's value.
//
// Parameters:
//   - value: the column.
//
// Returns:
//   - *float64: the value, or nil for NULL.
func nullable(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}

	return &value.Float64
}
