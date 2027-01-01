// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// insertRows writes each favorite of a set that is not one already, marked when the favorite says, or now.
//
// A favorite of a library its source gave before makes way for the new one, since its ref may be of another item.
//
// Parameters:
//   - ctx: bounds the writes.
//   - tx: the transaction.
//   - favs: the favorites, checked.
//
// Returns:
//   - int64: how many were written.
//   - error: the query or write failure.
func (l *Library) insertRows(ctx context.Context, tx *sql.Tx, favs []*Favorite) (int64, error) {
	var added int64

	// A sync writes thousands of favorites of one source, so each source is read once.
	libraries := make(map[string]int64, 1)

	for _, fav := range favs {
		library, known := libraries[fav.Source]
		if !known {
			var err error

			library, err = accounts.LibraryRevisionOf(ctx, tx, fav.Source)
			if err != nil {
				return 0, fmt.Errorf("insert favorite: %w", err)
			}

			libraries[fav.Source] = library
		}

		written, err := l.insertRow(ctx, tx, fav, library)
		if err != nil {
			return 0, err
		}

		added += written
	}

	return added, nil
}

// insertRow writes one favorite unless it is one already.
//
// Parameters:
//   - ctx: bounds the writes.
//   - tx: the transaction.
//   - fav: the favorite.
//   - library: the revision at which its source began to give the library it gives now.
//
// Returns:
//   - int64: 1 for a favorite written, or 0 for one that was a favorite of the library before.
//   - error: the write failure.
func (l *Library) insertRow(ctx context.Context, tx *sql.Tx, fav *Favorite, library int64) (int64, error) {
	kind, ref := fav.Kind.String(), []byte(fav.Ref)

	_, err := tx.ExecContext(ctx, `DELETE FROM favorites
		WHERE kind = ? AND source = ? AND ref = ? AND library_revision < ?`, kind, fav.Source, ref, library)
	if err != nil {
		return 0, fmt.Errorf("delete the favorite of an earlier library: %w", err)
	}

	added, err := store.Affected(ctx, tx, `INSERT INTO favorites (kind, source, ref, title, artist, artist_ref,
		album, album_ref, year, duration_ms, added, library_revision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (kind, source, ref) DO NOTHING`,
		kind, fav.Source, ref, fav.Title, fav.Artist, cleanRef(fav.ArtistRef), fav.Album, cleanRef(fav.AlbumRef),
		fav.Year, fav.Duration.Milliseconds(), cmp.Or(fav.Added, l.now()).Unix(), library)
	if err != nil {
		return 0, fmt.Errorf("insert favorite: %w", err)
	}

	return added, nil
}

// deleteRows deletes the favorites with keys in a transaction.
//
// Parameters:
//   - ctx: bounds the writes.
//   - tx: the transaction.
//   - keys: the kind, source, and ref of each favorite.
//
// Returns:
//   - int64: how many were favorites.
//   - error: the write failure.
func deleteRows(ctx context.Context, tx *sql.Tx, keys []Key) (int64, error) {
	var removed int64

	for _, key := range keys {
		deleted, err := store.Affected(ctx, tx, `DELETE FROM favorites WHERE kind = ? AND source = ? AND ref = ?`,
			key.Kind.String(), key.Source, []byte(key.Ref))
		if err != nil {
			return 0, fmt.Errorf("delete favorite: %w", err)
		}

		removed += deleted
	}

	return removed, nil
}
