// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Rekey keys the names in every copy again under articles, from the names and sort titles the
// copies keep, and writes the rows whose keys change.
//
// It runs as one write, so no copy is made between the read and the keys. Call it once the articles
// in force change.
//
// Parameters:
//   - ctx: bounds the write.
//   - articles: the articles names sort without.
//
// Returns:
//   - int: how many albums and tracks have new keys.
//   - error: the read or write failure.
func (s *Store) Rekey(ctx context.Context, articles catalog.Articles) (int, error) {
	changed := 0

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		albums, err := rekeyAlbums(ctx, tx, articles)
		if err != nil {
			return err
		}

		tracks, err := rekeyTracks(ctx, tx, articles)
		if err != nil {
			return err
		}

		changed = albums + tracks

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("key copied names again: %w", err)
	}

	s.keyed.Add(1)

	return changed, nil
}

// rekeyAlbums keys the copied albums again by the artist each is filed under and by its title, or
// by the title its server sorts it under.
//
// Parameters:
//   - ctx: bounds the statements.
//   - tx: the write.
//   - articles: the articles names sort without.
//
// Returns:
//   - int: how many albums have new keys.
//   - error: the read or write failure.
func rekeyAlbums(ctx context.Context, tx *sql.Tx, articles catalog.Articles) (int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id, who, album, album_sort, who_key, album_key FROM mirror_albums")
	if err != nil {
		return 0, fmt.Errorf("read albums: %w", err)
	}

	defer rows.Close()

	rekeyed := make(map[int64][2]string)

	for rows.Next() {
		var (
			id                    int64
			who, album, albumSort string
			held                  [2]string
		)

		err = rows.Scan(&id, &who, &album, &albumSort, &held[0], &held[1])
		if err != nil {
			return 0, fmt.Errorf("read albums: %w", err)
		}

		keys := [2]string{articles.SortKey(who, ""), articles.SortKey(album, albumSort)}
		if keys != held {
			rekeyed[id] = keys
		}
	}

	err = rows.Err()
	if err != nil {
		return 0, fmt.Errorf("read albums: %w", err)
	}

	update, err := tx.PrepareContext(ctx, "UPDATE mirror_albums SET who_key = ?, album_key = ? WHERE id = ?")
	if err != nil {
		return 0, fmt.Errorf("prepare: %w", err)
	}

	defer update.Close()

	for id, keys := range rekeyed {
		_, err = update.ExecContext(ctx, keys[0], keys[1], id)
		if err != nil {
			return 0, fmt.Errorf("key album %d: %w", id, err)
		}
	}

	return len(rekeyed), nil
}

// rekeyTracks keys the copied tracks again by title, artist, and album. A title the server sorts a
// track under takes the place of its own.
//
// Parameters:
//   - ctx: bounds the statements.
//   - tx: the write.
//   - articles: the articles names sort without.
//
// Returns:
//   - int: how many tracks have new keys.
//   - error: the read or write failure.
func rekeyTracks(ctx context.Context, tx *sql.Tx, articles catalog.Articles) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, title, title_sort, artist, album, title_key, artist_key, album_key
		FROM mirror_tracks`)
	if err != nil {
		return 0, fmt.Errorf("read tracks: %w", err)
	}

	defer rows.Close()

	rekeyed := make(map[int64][3]string)

	for rows.Next() {
		var (
			id                              int64
			title, titleSort, artist, album string
			held                            [3]string
		)

		err = rows.Scan(&id, &title, &titleSort, &artist, &album, &held[0], &held[1], &held[2])
		if err != nil {
			return 0, fmt.Errorf("read tracks: %w", err)
		}

		keys := [3]string{
			articles.SortKey(title, titleSort), articles.SortKey(artist, ""), articles.SortKey(album, ""),
		}
		if keys != held {
			rekeyed[id] = keys
		}
	}

	err = rows.Err()
	if err != nil {
		return 0, fmt.Errorf("read tracks: %w", err)
	}

	update, err := tx.PrepareContext(ctx,
		"UPDATE mirror_tracks SET title_key = ?, artist_key = ?, album_key = ? WHERE id = ?")
	if err != nil {
		return 0, fmt.Errorf("prepare: %w", err)
	}

	defer update.Close()

	for id, keys := range rekeyed {
		_, err = update.ExecContext(ctx, keys[0], keys[1], keys[2], id)
		if err != nil {
			return 0, fmt.Errorf("key track %d: %w", id, err)
		}
	}

	return len(rekeyed), nil
}
