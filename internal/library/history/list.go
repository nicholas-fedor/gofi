// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// playColumns lists the columns of a play row, in the order a scan reads them.
const playColumns = `id, source, ref, title, artist, artist_ref, album, album_ref, year, duration_ms,
	stream_title, started, heard_ms`

// List returns one page of the plays, newest first. A page shorter than its limit ends the listing,
// and an offset at or past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return. A limit of 0 or less returns every play from the offset.
//
// Returns:
//   - catalog.Page[Play]: the plays, with how many there are as the total.
//   - error: the query failure.
func (l *Log) List(ctx context.Context, query catalog.ListQuery) (catalog.Page[Play], error) {
	var total int

	err := l.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM plays`).Scan(&total)
	if err != nil {
		return catalog.Page[Play]{}, fmt.Errorf("count plays: %w", err)
	}

	limit := query.Limit
	if limit <= 0 {
		limit = math.MaxInt32
	}

	plays, err := store.Rows(ctx, l.db.Read(), scanPlay,
		`SELECT `+playColumns+` FROM plays ORDER BY id DESC LIMIT ? OFFSET ?`, limit, max(query.Offset, 0))
	if err != nil {
		return catalog.Page[Play]{}, fmt.Errorf("list plays: %w", err)
	}

	return catalog.Page[Play]{Items: plays, Total: total, Skipped: 0}, nil
}

// Length returns how long the plays' entries are together. A play of a station adds nothing because
// it has no length.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - [time.Duration]: the length.
//   - error: the query failure.
func (l *Log) Length(ctx context.Context) (time.Duration, error) {
	var total int64

	err := l.db.Read().QueryRowContext(ctx, `SELECT COALESCE(SUM(duration_ms), 0) FROM plays`).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("add up plays: %w", err)
	}

	return time.Duration(total) * time.Millisecond, nil
}

// PlayCount returns how many of an item's plays counted and when the last of them started. The
// count covers each play since the history was last cleared, or since the source changed its library. It
// includes the plays past the newest 10000 the history keeps.
//
// Parameters:
//   - ctx: bounds the query.
//   - key: the item. A station's has its ID and never an address.
//
// Returns:
//   - catalog.PlayCount: the count, or the zero count for an item with no play kept.
//   - error: the query failure.
func (l *Log) PlayCount(ctx context.Context, key Key) (catalog.PlayCount, error) {
	library, err := accounts.LibraryRevisionOf(ctx, l.db.Read(), key.Source)
	if err != nil {
		return catalog.PlayCount{}, fmt.Errorf("read play count: %w", err)
	}

	var plays, last int64

	err = l.db.Read().QueryRowContext(ctx, `SELECT plays, last FROM play_counts
		WHERE source = ? AND ref = ? AND library_revision = ?`,
		key.Source, []byte(key.Ref), library).Scan(&plays, &last)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return catalog.PlayCount{Last: time.Time{}, Count: 0}, nil
	case err != nil:
		return catalog.PlayCount{}, fmt.Errorf("read play count: %w", err)
	default:
		return catalog.PlayCount{Last: time.Unix(last, 0), Count: int(plays)}, nil
	}
}

// AlbumPlays returns how many plays the history counted of the tracks of each of a source's albums.
// It covers each play since the history was last cleared, and leaves out an album that has no
// counted play.
//
// Parameters:
//   - ctx: bounds the query.
//   - src: the source's key, such as local.
//
// Returns:
//   - map[string]int: the plays by album ref.
//   - error: the query failure.
func (l *Log) AlbumPlays(ctx context.Context, src string) (map[string]int, error) {
	rows, err := l.db.Read().QueryContext(ctx, `SELECT album_ref, sum(plays) FROM play_counts
		WHERE source = ? AND album_ref != '' GROUP BY album_ref`, src)
	if err != nil {
		return nil, fmt.Errorf("read album plays: %w", err)
	}

	defer rows.Close()

	counts := map[string]int{}

	for rows.Next() {
		var (
			album string
			plays int
		)

		err = rows.Scan(&album, &plays)
		if err != nil {
			return nil, fmt.Errorf("read album plays: %w", err)
		}

		counts[album] = plays
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read album plays: %w", err)
	}

	return counts, nil
}

// scanPlay reads one play row.
//
// Parameters:
//   - rows: the rows, at a row of a plays query.
//
// Returns:
//   - Play: the play.
//   - error: the scan failure.
func scanPlay(rows *sql.Rows) (Play, error) {
	var (
		play                       Play
		ref                        []byte
		durationMS, started, heard int64
	)

	err := rows.Scan(&play.ID, &play.Source, &ref, &play.Title, &play.Artist, &play.ArtistRef, &play.Album,
		&play.AlbumRef, &play.Year, &durationMS, &play.StreamTitle, &started, &heard)
	if err != nil {
		return Play{}, fmt.Errorf("read play: %w", err)
	}

	play.Ref = string(ref)
	play.Started = time.Unix(started, 0)
	play.Duration = time.Duration(durationMS) * time.Millisecond
	play.Heard = time.Duration(heard) * time.Millisecond

	return play, nil
}
