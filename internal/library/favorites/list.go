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

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// favoriteColumns lists the columns scanFavorite reads, in order.
const favoriteColumns = `kind, source, ref, title, artist, album, album_ref, year, duration_ms, added`

// The library marks the favorites among the stations the stations library lists.
var _ stations.Favorites = (*Library)(nil)

// FavoriteStations reports which of the stations with ids are favorites, as [Library.Is] tells
// it of their keys, so a listing of the stations can mark them and list them first.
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
		keys = append(keys, StationKey(id))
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

// Is reports which of a page of rows are favorites, in one query however many there are, so a
// listing can mark its rows as it shows them. A station is a favorite while the station that has
// its ID is the one marked, not a later one that took the ID of a removed station. A station's
// key holds its ID, so a radio queue item, whose ref is its stream URL, is first found as
// [Library.Current] finds it.
//
// Parameters:
//   - ctx: bounds the query.
//   - keys: the rows' kinds, sources and refs.
//
// Returns:
//   - map[Key]bool: true for each key that is a favorite. A key that is not has no entry.
//   - error: the query failure.
func (l *Library) Is(ctx context.Context, keys []Key) (map[Key]bool, error) {
	found := make(map[Key]bool, len(keys))
	if len(keys) == 0 {
		return found, nil
	}

	// A ref holds raw bytes, such as a file path that is not UTF-8, so each goes as hex.
	rows := make([][3]string, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, [3]string{key.Kind.String(), key.Source, hex.EncodeToString([]byte(key.Ref))})
	}

	// An array of strings always encodes, so Marshal cannot fail.
	list, _ := json.Marshal(rows)

	result, err := l.db.Read().QueryContext(ctx, `SELECT kind, source, ref FROM favorites
		WHERE (kind, source, ref) IN (SELECT value ->> 0, value ->> 1, unhex(value ->> 2) FROM json_each(?))
			AND (kind != 'station' OR EXISTS (SELECT 1 FROM radio_stations r
				WHERE CAST(r.id AS TEXT) = CAST(favorites.ref AS TEXT)))`,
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

// From returns one page of the favorites of a kind from one source, newest first, each with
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
//   - media.Page[Favorite]: the favorites, with how many of the kind the source has as the total.
//   - error: the query or check failure.
func (l *Library) From(ctx context.Context, kind Kind, key string, query media.ListQuery) (
	media.Page[Favorite], error,
) {
	return l.page(ctx, `WHERE kind = ?1 AND source = ?2`, query, kind.String(), key)
}

// List returns one page of the favorites of a kind, or of every kind, newest first, each with
// whether it can still play. A page shorter than its limit ends the listing, and an offset at or
// past the end returns an empty page.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - kind: the kind, or [AnyKind] for every kind.
//   - query: the page to return. A limit of 0 or less returns every favorite from the offset.
//
// Returns:
//   - media.Page[Favorite]: the favorites, with how many of the kind there are as the total.
//   - error: [ErrBadKind], or the query or check failure.
func (l *Library) List(ctx context.Context, kind Kind, query media.ListQuery) (media.Page[Favorite], error) {
	if kind < AnyKind || kind > KindStation {
		return media.Page[Favorite]{}, ErrBadKind
	}

	// AnyKind matches every row, as ?1 = 'any' holds for each.
	return l.page(ctx, `WHERE (?1 = 'any' OR kind = ?1)`, query, kind.String())
}

// Streams finds which of a set of radio streams are favorite stations. Each stream is found among
// the stations the user added by its address, as [Library.Current] finds the current item, and a
// stream of no station the user added is no favorite.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - urls: the streams' addresses.
//
// Returns:
//   - map[string]bool: true for each stream whose station is a favorite, false for the others of
//     a station the user added.
//   - error: the lookup failure.
func (l *Library) Streams(ctx context.Context, urls []string) (map[string]bool, error) {
	byStation := make(map[string]Key, len(urls))
	keys := make([]Key, 0, len(urls))

	for _, rawURL := range urls {
		item := stations.Item("", rawURL, "", 0)

		fav, err := l.Current(ctx, &item, KindStation)

		switch {
		case errors.Is(err, stations.ErrNotAdded):
			continue
		case err != nil:
			return nil, fmt.Errorf("find station: %w", err)
		default:
			byStation[rawURL] = fav.Key()
			keys = append(keys, fav.Key())
		}
	}

	answered, err := l.Is(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("find favorites: %w", err)
	}

	found := make(map[string]bool, len(byStation))
	for rawURL, station := range byStation {
		found[rawURL] = answered[station]
	}

	return found, nil
}

// mark sets whether each favorite can still play.
//
// Parameters:
//   - ctx: bounds the check.
//   - found: the favorites.
//
// Returns:
//   - error: the check failure.
func (l *Library) mark(ctx context.Context, found []Favorite) error {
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

// page returns one page of the favorites a filter selects, newest first, each with whether it
// can still play, and how many the filter selects.
//
// Parameters:
//   - ctx: bounds the queries and the check.
//   - filter: the WHERE clause, whose arguments are numbered from ?1.
//   - query: the page to return. A limit of 0 or less returns every favorite from the offset.
//   - args: the filter's arguments.
//
// Returns:
//   - media.Page[Favorite]: the page, with the count as its total.
//   - error: the query or check failure.
func (l *Library) page(ctx context.Context, filter string, query media.ListQuery, args ...any) (
	media.Page[Favorite], error,
) {
	var total int

	err := l.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM favorites `+filter, args...).Scan(&total)
	if err != nil {
		return media.Page[Favorite]{}, fmt.Errorf("count favorites: %w", err)
	}

	limit := query.Limit
	if limit <= 0 {
		limit = math.MaxInt32
	}

	// A bare ? takes the number after the largest the filter used.
	found, err := l.read(ctx, filter+` ORDER BY added DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, limit, max(query.Offset, 0))...)
	if err != nil {
		return media.Page[Favorite]{}, err
	}

	err = l.mark(ctx, found)
	if err != nil {
		return media.Page[Favorite]{}, err
	}

	return media.Page[Favorite]{Items: found, Total: total}, nil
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
//   - rows: the rows, at a row with [favoriteColumns].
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

	err := rows.Scan(&kind, &fav.Source, &ref, &fav.Title, &fav.Artist, &fav.Album, &fav.AlbumRef, &fav.Year,
		&durationMS, &added)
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
