// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Rekey keys the names of every indexed track again under articles, from the names and sort tags
// the index keeps, and writes the tracks whose keys change.
//
// The artist a folder files its albums under is keyed again too. It runs as one write, so no scan
// writes between the read and the keys. Call it once the articles in force change.
//
// Parameters:
//   - ctx: bounds the write.
//   - articles: the articles names sort without.
//
// Returns:
//   - int: how many tracks have new keys for their own names, plus how many are filed under a new key.
//   - error: the read or write failure.
func (s *Scanner) Rekey(ctx context.Context, articles catalog.Articles) (int, error) {
	changed := 0

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT id, title, artist, album, album_artist, title_sort, artist_sort, album_sort,
				album_artist_sort, title_key, artist_key, album_key, album_artist_key
			FROM tracks`)
		if err != nil {
			return fmt.Errorf("read names: %w", err)
		}

		rekeyed, err := rekeyedTracks(rows, articles)
		if err != nil {
			return err
		}

		update, err := tx.PrepareContext(ctx,
			"UPDATE tracks SET title_key = ?, artist_key = ?, album_key = ?, album_artist_key = ? WHERE id = ?")
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer update.Close()

		for id, keys := range rekeyed {
			_, err = update.ExecContext(ctx, keys[0], keys[1], keys[2], keys[3], id)
			if err != nil {
				return fmt.Errorf("key track %d: %w", id, err)
			}
		}

		filed, err := regroupTracks(ctx, tx, "", articles)
		if err != nil {
			return err
		}

		changed = len(rekeyed) + filed

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("key names again: %w", err)
	}

	return changed, nil
}

// rekeyedTracks reads tracks' names, sort tags, and keys, and returns the new keys of the tracks
// whose keys articles change, closing rows.
//
// Parameters:
//   - rows: each track's id, its four names, its four sort tags, and its four keys.
//   - articles: the articles names sort without.
//
// Returns:
//   - map[int64][4]string: the new keys, by track id.
//   - error: the read failure.
func rekeyedTracks(rows *sql.Rows, articles catalog.Articles) (map[int64][4]string, error) {
	defer rows.Close()

	rekeyed := make(map[int64][4]string)

	for rows.Next() {
		var (
			id                                int64
			title, artist, album, albumArtist string
			sorts                             catalog.SortNames
			held                              [4]string
		)

		err := rows.Scan(&id, &title, &artist, &album, &albumArtist, &sorts.Title, &sorts.Artist, &sorts.Album,
			&sorts.AlbumArtist, &held[0], &held[1], &held[2], &held[3])
		if err != nil {
			return nil, fmt.Errorf("read names: %w", err)
		}

		keys := sortKeys(articles, title, artist, album, albumArtist, &sorts)
		if keys != held {
			rekeyed[id] = keys
		}
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read names: %w", err)
	}

	return rekeyed, nil
}
