// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// upsert inserts or updates tracks in one transaction. Every track was read whole, header and
// tags included, so each is recorded as probed and with its loudness tags read.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - tracks: the tracks.
//
// Returns:
//   - error: the write failure.
func (s *Scanner) upsert(ctx context.Context, tracks []Track) error {
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album,
				album_artist, genre, track_no, disc_no, year, duration_ms, stream_codec,
				bit_depth, sample_rate, probed, track_gain, track_peak, album_gain, album_peak,
				gain_read)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, 1)
			ON CONFLICT (path) DO UPDATE SET
				root = excluded.root, size = excluded.size, mtime = excluded.mtime,
				codec = excluded.codec, title = excluded.title, artist = excluded.artist,
				album = excluded.album, album_artist = excluded.album_artist,
				genre = excluded.genre, track_no = excluded.track_no,
				disc_no = excluded.disc_no, year = excluded.year,
				duration_ms = excluded.duration_ms, stream_codec = excluded.stream_codec,
				bit_depth = excluded.bit_depth, sample_rate = excluded.sample_rate,
				probed = excluded.probed, track_gain = excluded.track_gain,
				track_peak = excluded.track_peak, album_gain = excluded.album_gain,
				album_peak = excluded.album_peak, gain_read = excluded.gain_read`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer stmt.Close()

		for i := range tracks {
			track := &tracks[i]

			args := append([]any{
				track.Root, []byte(track.Path), track.Size,
				track.ModTime.UnixNano(), track.Codec, track.Title, track.Artist, track.Album,
				track.AlbumArtist, track.Genre, track.TrackNo, track.DiscNo, track.Year,
				track.Duration.Milliseconds(), nullText(track.StreamCodec), nullCount(track.BitDepth),
				nullCount(track.SampleRate),
			}, gainArgs(&track.Gain)...)

			_, err = stmt.ExecContext(ctx, args...)
			if err != nil {
				return fmt.Errorf("save %s: %w", track.Path, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("save tracks: %w", err)
	}

	return nil
}

// saveRefreshed records what was read of unchanged files, in one transaction: the format of
// each file whose header was read, which marks it probed, and the gain data of each file whose
// loudness tags were read, which marks them read. The other tags stay as they are.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - files: the files, each with its path and what was read of it.
//
// Returns:
//   - error: the write failure.
func (s *Scanner) saveRefreshed(ctx context.Context, files []outcome) error {
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		formats, err := tx.PrepareContext(ctx, `
			UPDATE tracks SET stream_codec = ?, bit_depth = ?, sample_rate = ?, probed = 1
			WHERE path = ?`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer formats.Close()

		gains, err := tx.PrepareContext(ctx, `
			UPDATE tracks SET track_gain = ?, track_peak = ?, album_gain = ?, album_peak = ?,
				gain_read = 1
			WHERE path = ?`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer gains.Close()

		for i := range files {
			err = saveRefreshedFile(ctx, formats, gains, &files[i])
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("save refreshed files: %w", err)
	}

	return nil
}

// known returns the stored version of every track under root, and whether its header and its
// loudness tags were read.
//
// Parameters:
//   - ctx: bounds the query.
//   - root: the folder.
//
// Returns:
//   - map[string]indexed: the index's entry for each track, by path.
//   - error: the query failure.
func (s *Scanner) known(ctx context.Context, root string) (map[string]indexed, error) {
	return s.loadIndex(ctx, "SELECT path, size, mtime, probed, gain_read FROM tracks WHERE root = ?", root)
}

// loadIndex returns the index's entries a query selects, as known does.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: selects the path, size, mtime, probed and gain_read columns, in that order.
//   - args: the query's arguments.
//
// Returns:
//   - map[string]indexed: the index's entry for each track, by path.
//   - error: the query failure.
func (s *Scanner) loadIndex(ctx context.Context, query string, args ...any) (map[string]indexed, error) {
	rows, err := s.db.Read().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load index: %w", err)
	}

	defer rows.Close()

	known := make(map[string]indexed)

	for rows.Next() {
		var (
			path  []byte
			entry indexed
		)

		err = rows.Scan(&path, &entry.version.size, &entry.version.mtime, &entry.probed, &entry.gainRead)
		if err != nil {
			return nil, fmt.Errorf("load index: %w", err)
		}

		known[string(path)] = entry
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("load index: %w", err)
	}

	return known, nil
}

// prune removes known tracks that were not seen.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - known: the index's entry for every track under the folder, by path.
//   - seen: the paths the walk found.
//
// Returns:
//   - int: how many tracks were removed.
//   - error: the write failure.
func (s *Scanner) prune(ctx context.Context, known map[string]indexed, seen map[string]bool) (int, error) {
	var gone []string

	for path := range known {
		if !seen[path] {
			gone = append(gone, path)
		}
	}

	if len(gone) == 0 {
		return 0, nil
	}

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		for _, path := range gone {
			_, err := tx.ExecContext(ctx, "DELETE FROM tracks WHERE path = ?", []byte(path))
			if err != nil {
				return fmt.Errorf("remove %s: %w", path, err)
			}
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("prune index: %w", err)
	}

	return len(gone), nil
}

// dropOtherRoots removes tracks under folders that are not in roots.
func (s *Scanner) dropOtherRoots(ctx context.Context, roots []string) (int, error) {
	// A nil slice encodes as null, and NOT IN over json_each('null') matches nothing.
	if roots == nil {
		roots = []string{}
	}

	// A string slice always encodes, so Marshal cannot fail.
	list, _ := json.Marshal(roots)

	var removed int64

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		result, execErr := tx.ExecContext(ctx,
			"DELETE FROM tracks WHERE root NOT IN (SELECT value FROM json_each(?))",
			string(list))
		if execErr != nil {
			return fmt.Errorf("delete: %w", execErr)
		}

		removed, execErr = result.RowsAffected()
		if execErr != nil {
			return fmt.Errorf("count: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("remove old folders: %w", err)
	}

	return int(removed), nil
}

// nullText returns s for a nullable column, NULL when it is empty.
//
// Parameters:
//   - s: the text.
//
// Returns:
//   - [sql.NullString]: s, valid when it is not empty.
func nullText(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// nullCount returns n for a nullable column, NULL when it is not positive.
//
// Parameters:
//   - n: the count, such as a sample rate.
//
// Returns:
//   - [sql.NullInt64]: n, valid when it is positive.
func nullCount(n int) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(n), Valid: n > 0}
}

// saveRefreshedFile records what was read of one unchanged file.
//
// Parameters:
//   - ctx: bounds the statements.
//   - formats: the statement that records a format.
//   - gains: the statement that records gain data.
//   - file: the file, with what was read of it.
//
// Returns:
//   - error: the write failure.
func saveRefreshedFile(ctx context.Context, formats, gains *sql.Stmt, file *outcome) error {
	track := &file.track

	if file.refresh.header {
		_, err := formats.ExecContext(ctx, nullText(track.StreamCodec), nullCount(track.BitDepth),
			nullCount(track.SampleRate), []byte(track.Path))
		if err != nil {
			return fmt.Errorf("save %s: %w", track.Path, err)
		}
	}

	if file.refresh.gain {
		_, err := gains.ExecContext(ctx, append(gainArgs(&track.Gain), []byte(track.Path))...)
		if err != nil {
			return fmt.Errorf("save %s: %w", track.Path, err)
		}
	}

	return nil
}

// gainArgs returns gain data as the four nullable gain columns take it, in the order track gain,
// track peak, album gain and album peak.
//
// Parameters:
//   - gain: the gain data.
//
// Returns:
//   - []any: a [sql.NullFloat64] for each column, NULL for a value not given.
func gainArgs(gain *playback.Gain) []any {
	return []any{
		sql.NullFloat64{Float64: gain.TrackGain, Valid: gain.TrackGainKnown},
		sql.NullFloat64{Float64: gain.TrackPeak, Valid: gain.TrackPeakKnown},
		sql.NullFloat64{Float64: gain.AlbumGain, Valid: gain.AlbumGainKnown},
		sql.NullFloat64{Float64: gain.AlbumPeak, Valid: gain.AlbumPeakKnown},
	}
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
