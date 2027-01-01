// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// SyncServer brings the favorites of a server's tracks, albums, and artists in line with the ones
// the server keeps, and from then on a change to them goes to the server first.
//
// The first sync of a source marks on the server every favorite gofi kept of its items before. A
// favorite the server cannot mark, such as an artist gofi kept by its name, goes. One of a library the
// source gave before goes too, since it is of another server or another user's.
//
// Parameters:
//   - ctx: bounds the requests and the write.
//   - key: the key of the server's source.
//   - stars: the server.
//
// Returns:
//   - error: the failure to list or mark the server's favorites, or the write failure. On a failure
//     the favorites stay as they were.
func (l *Library) SyncServer(ctx context.Context, key string, stars source.Starrer) error {
	starred, err := stars.Starred(ctx)
	if err != nil {
		return fmt.Errorf("list %s favorites: %w", key, err)
	}

	owners, err := l.owners(ctx)
	if err != nil {
		return err
	}

	kept, current, err := l.keptOf(ctx, key)
	if err != nil {
		return err
	}

	want := favoritesOf(&starred)

	if !owners[key] {
		want, err = adopt(ctx, stars, current, want)
		if err != nil {
			return fmt.Errorf("mark %s favorites: %w", key, err)
		}
	}

	changed, err := l.replace(ctx, key, kept, want)
	if err != nil {
		return err
	}

	if changed {
		l.changed()
	}

	return nil
}

// keptOf returns the keys of the favorite tracks, albums, and artists of a source.
//
// Parameters:
//   - ctx: bounds the query.
//   - key: the source's key.
//
// Returns:
//   - kept: every key.
//   - current: the keys of those marked in the library the source gives now.
//   - err: the query failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func (l *Library) keptOf(ctx context.Context, key string) (kept, current []Key, err error) {
	library, err := accounts.LibraryRevisionOf(ctx, l.db.Read(), key)
	if err != nil {
		return nil, nil, fmt.Errorf("read favorites of %s: %w", key, err)
	}

	rows, err := l.db.Read().QueryContext(ctx, `SELECT kind, ref, library_revision FROM favorites
		WHERE source = ? AND kind IN ('track', 'album', 'artist')`, key)
	if err != nil {
		return nil, nil, fmt.Errorf("read favorites of %s: %w", key, err)
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			kind     string
			ref      []byte
			revision int64
		)

		err = rows.Scan(&kind, &ref, &revision)
		if err != nil {
			return nil, nil, fmt.Errorf("read favorites of %s: %w", key, err)
		}

		parsed, kindErr := ParseKind(kind)
		if kindErr != nil {
			continue
		}

		item := Key{Source: key, Ref: string(ref), Kind: parsed}

		kept = append(kept, item)

		if revision == library {
			current = append(current, item)
		}
	}

	err = rows.Err()
	if err != nil {
		return nil, nil, fmt.Errorf("read favorites of %s: %w", key, err)
	}

	return kept, current, nil
}

// replace makes a source's favorite tracks, albums, and artists the ones a server keeps, and records that
// the server keeps them from then on.
//
// It deletes the ones kept that the server does not keep and adds the server's that gofi does not keep. A
// favorite both keep stays as gofi kept it, unless it is of a library the source gave before.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: the source's key.
//   - kept: the favorites gofi kept of the source's items.
//   - want: the favorites to keep, each with its snapshot. One gofi keeps of this library already stays as it is.
//
// Returns:
//   - bool: whether a favorite changed.
//   - error: the write failure.
func (l *Library) replace(ctx context.Context, key string, kept []Key, want map[Key]*Favorite) (bool, error) {
	var changed int64

	gone := slices.DeleteFunc(slices.Clone(kept), func(k Key) bool { return want[k] != nil })

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO favorite_owners (source) VALUES (?) ON CONFLICT DO NOTHING`, key)
		if execErr != nil {
			return fmt.Errorf("record favorite owner: %w", execErr)
		}

		removed, execErr := deleteRows(ctx, tx, gone)
		if execErr != nil {
			return execErr
		}

		added, execErr := l.insertRows(ctx, tx, slices.Collect(maps.Values(want)))
		if execErr != nil {
			return execErr
		}

		changed = removed + added

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("sync %s favorites: %w", key, err)
	}

	return changed > 0, nil
}

// adopt marks on a server the favorites gofi kept of its items that the server does not keep yet,
// in one call.
//
// A server that refuses the call has them marked one at a time instead, leaving out each refusal,
// and its favorites are then read again.
//
// Parameters:
//   - ctx: bounds the requests.
//   - stars: the server.
//   - kept: the favorites gofi kept of the server's items.
//   - want: the server's favorites.
//
// Returns:
//   - map[Key]*Favorite: the server's favorites after the marks.
//   - error: the failure to read them again.
func adopt(ctx context.Context, stars source.Starrer, kept []Key, want map[Key]*Favorite) (map[Key]*Favorite, error) {
	missing := slices.DeleteFunc(slices.Clone(kept), func(k Key) bool { return want[k] != nil })
	if len(missing) == 0 {
		return want, nil
	}

	if stars.Star(ctx, refsOf(missing)) != nil {
		for _, k := range missing {
			_ = stars.Star(ctx, refsOf([]Key{k})) //nolint:errcheck // The list read below tells which marks it took.
		}
	}

	starred, err := stars.Starred(ctx)
	if err != nil {
		return nil, fmt.Errorf("list favorites again: %w", err)
	}

	return favoritesOf(&starred), nil
}

// favoritesOf returns the favorites of a server's starred items, each with when it was marked where
// the server says. An item that cannot be a favorite, such as one whose ref is an address, is left
// out.
//
// Parameters:
//   - starred: the server's favorites.
//
// Returns:
//   - map[Key]*Favorite: the favorites, by key.
func favoritesOf(starred *source.Starred) map[Key]*Favorite {
	favs := make(map[Key]*Favorite, len(starred.Tracks)+len(starred.Albums)+len(starred.Artists))

	keep := func(fav Favorite, at time.Time) {
		if check(&fav) != nil {
			return
		}

		fav.Added = at

		favs[fav.Key()] = &fav
	}

	for _, marked := range starred.Tracks {
		item := queue.ItemOf(marked.Item)

		fav, err := fromItem(&item, KindTrack)
		if err == nil {
			keep(fav, marked.At)
		}
	}

	for i := range starred.Albums {
		keep(FromAlbum(&starred.Albums[i].Item), starred.Albums[i].At)
	}

	for i := range starred.Artists {
		keep(fromArtist(&starred.Artists[i].Item), starred.Artists[i].At)
	}

	return favs
}
