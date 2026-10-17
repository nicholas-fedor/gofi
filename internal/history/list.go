// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// playColumns lists the columns scanPlay reads, in order.
const playColumns = `id, source, ref, title, artist, album, album_ref, year, duration_ms, stream_title, started,
	heard_ms`

// List returns one page of the plays, newest first. A page shorter than its limit ends the
// listing, and an offset at or past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return. A limit of 0 or less returns every play from the offset.
//
// Returns:
//   - sources.Page[Play]: the plays, with how many there are as the total.
//   - error: the query failure.
func (l *Log) List(ctx context.Context, query sources.ListQuery) (sources.Page[Play], error) {
	var total int

	err := l.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM plays`).Scan(&total)
	if err != nil {
		return sources.Page[Play]{}, fmt.Errorf("count plays: %w", err)
	}

	limit := query.Limit
	if limit <= 0 {
		limit = math.MaxInt32
	}

	rows, err := l.db.Read().QueryContext(ctx, `SELECT `+playColumns+` FROM plays ORDER BY id DESC LIMIT ? OFFSET ?`,
		limit, max(query.Offset, 0))
	if err != nil {
		return sources.Page[Play]{}, fmt.Errorf("list plays: %w", err)
	}

	defer rows.Close()

	var plays []Play

	for rows.Next() {
		play, scanErr := scanPlay(rows)
		if scanErr != nil {
			return sources.Page[Play]{}, scanErr
		}

		plays = append(plays, play)
	}

	err = rows.Err()
	if err != nil {
		return sources.Page[Play]{}, fmt.Errorf("list plays: %w", err)
	}

	return sources.Page[Play]{Items: plays, Total: total}, nil
}

// LastPlayed returns when each of a page of rows last started a play that counted, in one query
// however many there are, so a listing can show it as it shows them. A station is found by its
// ID, as a play keeps it, and only its plays since the station with that ID was added count, so
// a station that takes the ID of a removed one never shows the removed one's plays.
//
// Parameters:
//   - ctx: bounds the query.
//   - keys: the rows' sources and refs.
//
// Returns:
//   - map[Key]time.Time: when each key's last play started. A key never played has no entry.
//   - error: the query failure.
func (l *Log) LastPlayed(ctx context.Context, keys []Key) (map[Key]time.Time, error) {
	found := make(map[Key]time.Time, len(keys))
	if len(keys) == 0 {
		return found, nil
	}

	// A ref holds raw bytes, such as a file path that is not UTF-8, so each goes as hex.
	pairs := make([][2]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, [2]string{key.Source, hex.EncodeToString([]byte(key.Ref))})
	}

	// An array of strings always encodes, so Marshal cannot fail.
	list, _ := json.Marshal(pairs)

	rows, err := l.db.Read().QueryContext(ctx, `SELECT source, ref, max(started) FROM plays
		WHERE ref != X'' AND (source, ref) IN (SELECT value ->> 0, unhex(value ->> 1) FROM json_each(?1))
			AND (source != ?2 OR EXISTS (SELECT 1 FROM radio_stations r
				WHERE CAST(r.id AS TEXT) = CAST(plays.ref AS TEXT) AND r.added <= plays.started))
		GROUP BY source, ref`, string(list), radio.Name)
	if err != nil {
		return nil, fmt.Errorf("find plays: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			key     Key
			ref     []byte
			started int64
		)

		err = rows.Scan(&key.Source, &ref, &started)
		if err != nil {
			return nil, fmt.Errorf("find plays: %w", err)
		}

		key.Ref = string(ref)
		found[key] = time.Unix(started, 0)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("find plays: %w", err)
	}

	return found, nil
}

// scanPlay reads one play row.
//
// Parameters:
//   - rows: the rows, at a row with [playColumns].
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

	err := rows.Scan(&play.ID, &play.Source, &ref, &play.Title, &play.Artist, &play.Album, &play.AlbumRef, &play.Year,
		&durationMS, &play.StreamTitle, &started, &heard)
	if err != nil {
		return Play{}, fmt.Errorf("read play: %w", err)
	}

	play.Ref = string(ref)
	play.Started = time.Unix(started, 0)
	play.Duration = time.Duration(durationMS) * time.Millisecond
	play.Heard = time.Duration(heard) * time.Millisecond

	return play, nil
}
