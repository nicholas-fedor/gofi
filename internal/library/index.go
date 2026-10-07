// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// upsert inserts or updates tracks in one transaction.
func (s *Scanner) upsert(ctx context.Context, tracks []Track) error {
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album,
				album_artist, genre, track_no, disc_no, year, duration_ms)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (path) DO UPDATE SET
				root = excluded.root, size = excluded.size, mtime = excluded.mtime,
				codec = excluded.codec, title = excluded.title, artist = excluded.artist,
				album = excluded.album, album_artist = excluded.album_artist,
				genre = excluded.genre, track_no = excluded.track_no,
				disc_no = excluded.disc_no, year = excluded.year,
				duration_ms = excluded.duration_ms`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer stmt.Close()

		for i := range tracks {
			track := &tracks[i]

			_, err = stmt.ExecContext(ctx, track.Root, []byte(track.Path), track.Size,
				track.ModTime.UnixNano(), track.Codec, track.Title, track.Artist, track.Album,
				track.AlbumArtist, track.Genre, track.TrackNo, track.DiscNo, track.Year,
				track.Duration.Milliseconds())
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

// known returns the stored version of every track under root.
func (s *Scanner) known(ctx context.Context, root string) (map[string]stamp, error) {
	rows, err := s.db.Read().QueryContext(ctx,
		"SELECT path, size, mtime FROM tracks WHERE root = ?", root)
	if err != nil {
		return nil, fmt.Errorf("load index: %w", err)
	}

	defer rows.Close()

	known := make(map[string]stamp)

	for rows.Next() {
		var (
			path    []byte
			version stamp
		)

		err = rows.Scan(&path, &version.size, &version.mtime)
		if err != nil {
			return nil, fmt.Errorf("load index: %w", err)
		}

		known[string(path)] = version
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("load index: %w", err)
	}

	return known, nil
}

// prune removes known tracks that were not seen.
func (s *Scanner) prune(ctx context.Context, known map[string]stamp, seen map[string]bool) (int, error) {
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
			"DELETE FROM tracks WHERE source_id = 0 AND root NOT IN (SELECT value FROM json_each(?))",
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
