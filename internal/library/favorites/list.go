// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// favoriteColumns lists the columns of a favorite row, in the order a scan reads them.
const favoriteColumns = `kind, source, ref, title, artist, artist_ref, album, album_ref, year, duration_ms,
	added`

// FavoriteStations reports which of the stations with ids are favorites, as [Library.Is] tells it
// of their keys. A listing of the stations uses it to mark them and list them first.
//
// Parameters:
//   - ctx: bounds the query.
//   - ids: the stations' IDs.
//
// Returns:
//   - map[int64]bool: true for each station that is a favorite. One that is not has no entry.
//   - error: the query failure.
func (l *Library) FavoriteStations(ctx context.Context, ids []int64) (map[int64]bool, error) {
	keys := make([]Key, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, stationKey(id))
	}

	found, err := l.Is(ctx, keys)
	if err != nil {
		return nil, err
	}

	marked := make(map[int64]bool, len(found))

	for i, id := range ids {
		if found[keys[i]] {
			marked[id] = true
		}
	}

	return marked, nil
}

// Is reports which of a page of rows are favorites. It makes one query for the whole page, so a
// listing can mark its rows as it shows them. A station's key has the station's ID, and no later
// station takes that ID. A removed station's favorite remains a favorite until it is unmarked. A
// queued radio stream's key ([StreamKey]) is a favorite while the station the user added with its
// address is one, found as [Library.Current] finds the current item. A stream of no station the
// user added is no favorite.
//
// Parameters:
//   - ctx: bounds the lookups and the query.
//   - keys: the rows' kinds, sources and refs.
//
// Returns:
//   - map[Key]bool: true for each key that is a favorite. A key that is not has no entry.
//   - error: the lookup or query failure.
func (l *Library) Is(ctx context.Context, keys []Key) (map[Key]bool, error) {
	asked := make([]Key, 0, len(keys))
	stationOf := make(map[Key]Key)

	for _, key := range keys {
		if !key.stream() {
			asked = append(asked, key)

			continue
		}

		item := stations.Item("", key.Ref, "", "", 0)

		fav, err := l.Current(ctx, &item, KindStation)

		switch {
		case errors.Is(err, stations.ErrNotAdded):
			// A stream of no station the user added is no favorite.
		case err != nil:
			return nil, fmt.Errorf("find station: %w", err)
		default:
			stationOf[key] = fav.Key()
			asked = append(asked, fav.Key())
		}
	}

	answered, err := l.marked(ctx, asked)
	if err != nil {
		return nil, err
	}

	found := make(map[Key]bool, len(answered))

	for _, key := range keys {
		row, ok := stationOf[key]
		if !ok {
			row = key
		}

		if answered[row] {
			found[key] = true
		}
	}

	return found, nil
}

// From returns one page of the favorites of a kind from one source, newest first. Each comes with
// whether it can still play. A page shorter than its limit ends the listing, and an offset at or
// past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - kind: the kind.
//   - key: the key of the source.
//   - query: the page to return. A limit of 0 or less returns every favorite from the offset.
//
// Returns:
//   - catalog.Page[Favorite]: the favorites, with how many of the kind the source has as the total.
//   - error: the query or check failure.
func (l *Library) From(ctx context.Context, kind Kind, key string, query catalog.ListQuery) (
	catalog.Page[Favorite], error,
) {
	return l.page(ctx, `WHERE kind = ?1 AND source = ?2`, query, kind.String(), key)
}

// List returns one page of the favorites of a kind, or of every kind, newest first. Each comes with
// whether it can still play. A page shorter than its limit ends the listing, and an offset at or
// past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - kind: the kind, or [AnyKind] for every kind.
//   - query: the page to return. A limit of 0 or less returns every favorite from the offset.
//
// Returns:
//   - catalog.Page[Favorite]: the favorites, with how many of the kind there are as the total.
//   - error: a refusal of the kind, or the query or check failure.
func (l *Library) List(ctx context.Context, kind Kind, query catalog.ListQuery) (catalog.Page[Favorite], error) {
	if kind < AnyKind || kind > KindStation {
		return catalog.Page[Favorite]{}, errBadKind
	}

	// AnyKind matches every row, as ?1 = 'any' holds for each.
	return l.page(ctx, `WHERE (?1 = 'any' OR kind = ?1)`, query, kind.String())
}

// marked reports which of a page of rows are favorites, in one query.
//
// Parameters:
//   - ctx: bounds the query.
//   - keys: the rows' kinds, sources and refs, none of them a stream's.
//
// Returns:
//   - map[Key]bool: true for each key that is a favorite. A key that is not has no entry.
//   - error: the query failure.
func (l *Library) marked(ctx context.Context, keys []Key) (map[Key]bool, error) {
	found := make(map[Key]bool, len(keys))
	if len(keys) == 0 {
		return found, nil
	}

	// A ref can be raw bytes, such as a file path that is not UTF-8. Each ref is sent as hex.
	rows := make([][3]string, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, [3]string{key.Kind.String(), key.Source, hex.EncodeToString([]byte(key.Ref))})
	}

	// An array of strings always encodes, so Marshal cannot fail.
	list, _ := json.Marshal(rows)

	result, err := l.db.Read().QueryContext(ctx, `SELECT kind, source, ref FROM favorites
		WHERE (kind, source, ref) IN (SELECT value ->> 0, value ->> 1, unhex(value ->> 2) FROM json_each(?))`,
		string(list))
	if err != nil {
		return nil, fmt.Errorf("find favorites: %w", err)
	}

	defer result.Close()

	for result.Next() {
		var (
			kind string
			key  Key
			ref  []byte
		)

		err = result.Scan(&kind, &key.Source, &ref)
		if err != nil {
			return nil, fmt.Errorf("find favorites: %w", err)
		}

		key.Kind, key.Ref = kindOf(kind), string(ref)
		found[key] = true
	}

	err = result.Err()
	if err != nil {
		return nil, fmt.Errorf("find favorites: %w", err)
	}

	return found, nil
}

// markAvailability sets whether each favorite can still play.
//
// Parameters:
//   - ctx: bounds the check.
//   - found: the favorites.
//
// Returns:
//   - error: the check failure.
func (l *Library) markAvailability(ctx context.Context, found []Favorite) error {
	if len(found) == 0 {
		return nil
	}

	marks, err := l.checker.Check(ctx, found)
	if err != nil {
		return fmt.Errorf("check favorites: %w", err)
	}

	for i := range found {
		found[i].Availability = availability.SourceGone
		if i < len(marks) {
			found[i].Availability = marks[i]
		}
	}

	return nil
}

// page returns one page of the favorites a filter selects, newest first. Each comes with whether it
// can still play. It also returns how many the filter selects.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - filter: the WHERE clause, whose arguments are numbered from ?1.
//   - query: the page to return. A limit of 0 or less returns every favorite from the offset.
//   - args: the filter's arguments.
//
// Returns:
//   - catalog.Page[Favorite]: the page, with the count as its total.
//   - error: the query or check failure.
func (l *Library) page(ctx context.Context, filter string, query catalog.ListQuery, args ...any) (
	catalog.Page[Favorite], error,
) {
	var total int

	err := l.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM favorites `+filter, args...).Scan(&total)
	if err != nil {
		return catalog.Page[Favorite]{}, fmt.Errorf("count favorites: %w", err)
	}

	limit := query.Limit
	if limit <= 0 {
		limit = math.MaxInt32
	}

	// A bare ? takes the number after the largest the filter used.
	found, err := l.read(ctx, filter+` ORDER BY added DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, limit, max(query.Offset, 0))...)
	if err != nil {
		return catalog.Page[Favorite]{}, err
	}

	err = l.markAvailability(ctx, found)
	if err != nil {
		return catalog.Page[Favorite]{}, err
	}

	return catalog.Page[Favorite]{Items: found, Total: total}, nil
}

// read returns the favorites a filter selects.
//
// Parameters:
//   - ctx: bounds the query.
//   - where: the WHERE, ORDER and LIMIT clauses.
//   - args: their arguments.
//
// Returns:
//   - []Favorite: the favorites, each marked available.
//   - error: the query failure.
func (l *Library) read(ctx context.Context, where string, args ...any) ([]Favorite, error) {
	found, err := store.Rows(ctx, l.db.Read(), scanFavorite,
		`SELECT `+favoriteColumns+` FROM favorites `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}

	return found, nil
}

// scanFavorite reads one favorite row.
//
// Parameters:
//   - rows: the rows, at a row of a favorites query.
//
// Returns:
//   - Favorite: the favorite, marked available.
//   - error: the scan failure.
func scanFavorite(rows *sql.Rows) (Favorite, error) {
	var (
		fav        Favorite
		kind       string
		ref        []byte
		durationMS int64
		added      int64
	)

	err := rows.Scan(&kind, &fav.Source, &ref, &fav.Title, &fav.Artist, &fav.ArtistRef, &fav.Album, &fav.AlbumRef,
		&fav.Year, &durationMS, &added)
	if err != nil {
		return Favorite{}, fmt.Errorf("read favorite: %w", err)
	}

	fav.Kind, fav.Ref = kindOf(kind), string(ref)
	fav.Duration = time.Duration(durationMS) * time.Millisecond
	fav.Added = time.Unix(added, 0)

	return fav, nil
}

// kindOf returns the kind a stored name names.
//
// Parameters:
//   - name: the name, as the kind column holds it.
//
// Returns:
//   - Kind: the kind, or [AnyKind] for a name no kind has.
func kindOf(name string) Kind {
	kind, err := ParseKind(name)
	if err != nil {
		return AnyKind
	}

	return kind
}
