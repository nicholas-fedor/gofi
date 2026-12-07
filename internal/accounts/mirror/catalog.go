// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// albumListing names a listing of every album of the source in one order.
type albumListing struct {
	// sort is the order.
	sort catalog.AlbumSort
	// reversed reports whether the order runs the other way.
	reversed bool
}

// Catalog lists one source's albums, artists and tracks from the mirror's copies, a page at a
// time, in the orders the local files list in. Its artists are the album artists of its albums.
// It keeps the order of each listing last asked for, so a page costs the same at any depth. Every
// listing fails with [ErrNoCopy] while the mirror holds no whole copy to list from.
//
// It is safe for concurrent use.
type Catalog struct {
	// db is the open store.
	db *store.Store
	// source is the key of the source.
	source string
	// tracks holds the ids of the tracks of the track listings last asked for.
	tracks catalog.Kept[trackListing, int64]
	// albums holds the albums of the album listings last asked for.
	albums catalog.Kept[albumListing, catalog.Album]
}

const (
	// albumColumns lists the columns of an album row, in the order the album scan reads them.
	albumColumns = "a.ref, a.who, a.artist_ref, a.album, a.year, a.tracks, a.duration_ms, a.genre, a.added"
)

// Albums returns one page of the source's albums in the query's order, either way, or of the
// albums of one artist, genre or decade.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the listing holds.
//   - error: [catalog.ErrBadAlbumQuery], [catalog.ErrUnsupportedSort] for an order a copy cannot
//     list in, such as by plays, [ErrNoCopy] while the mirror holds no copy of the albums, or the
//     query failure.
func (c *Catalog) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	order, err := store.AlbumOrderBy(&query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err //nolint:wrapcheck // It names the order.
	}

	var listed catalog.Page[catalog.Album]

	err = c.db.View(ctx, func(tx *sql.Tx) error {
		var pageErr error

		if query.Artist == "" && query.Genre == "" && query.Decade == 0 {
			listed.Items, listed.Total, pageErr = c.everyAlbum(ctx, tx, &query, order)

			return pageErr
		}

		listed, pageErr = c.narrowedAlbums(ctx, tx, &query, order)

		return pageErr
	})
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("list the albums of %s: %w", c.source, err)
	}

	return listed, nil
}

// Artists returns one page of the source's album artists in the query's order, either way: the
// artists its albums name, each with how many albums it has.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], [ErrNoCopy] while the mirror holds no copy of the albums,
//     or the query failure.
func (c *Catalog) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckArtistQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	listed := catalog.Page[catalog.Artist]{Items: nil, Total: 0}

	err = c.db.View(ctx, func(tx *sql.Tx) error {
		gen, genErr := c.gen(ctx, tx, Albums)
		if genErr != nil {
			return genErr
		}

		// The window count runs over the groups before LIMIT applies, so it counts the listing.
		//nolint:gosec // The order is one of the store's own ORDER BY terms.
		rows, queryErr := tx.QueryContext(ctx, `
			SELECT a.artist_ref, a.who, COUNT(*), COUNT(*) OVER ()
			FROM mirror_albums a
			WHERE a.source = ? AND a.gen = ? AND a.artist_ref != ''
			GROUP BY a.artist_ref
			ORDER BY `+store.ArtistOrderBy(&query)+`
			LIMIT ? OFFSET ?`, c.source, gen, query.Limit, query.Offset)
		if queryErr != nil {
			return queryErr //nolint:wrapcheck // The wrap below names the listing.
		}

		defer func() { _ = rows.Close() }()

		for rows.Next() {
			artist := catalog.Artist{Source: c.source, Ref: "", Name: "", Albums: 0}

			scanErr := rows.Scan(&artist.Ref, &artist.Name, &artist.Albums, &listed.Total)
			if scanErr != nil {
				return scanErr //nolint:wrapcheck // The wrap below names the listing.
			}

			listed.Items = append(listed.Items, artist)
		}

		if rows.Err() != nil || len(listed.Items) > 0 || query.Offset == 0 {
			return rows.Err()
		}

		// A page past the end has no row to carry the count.
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT a.artist_ref) FROM mirror_albums a
			WHERE a.source = ? AND a.gen = ? AND a.artist_ref != ''`, c.source, gen).Scan(&listed.Total)
	})
	if err != nil {
		return catalog.Page[catalog.Artist]{}, fmt.Errorf("list the artists of %s: %w", c.source, err)
	}

	return listed, nil
}

// everyAlbum returns one page of a listing of every album of the source, from the kept listing.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the read the page belongs to.
//   - query: the page, of a listing no artist, genre or decade narrows.
//   - order: the ORDER BY terms of the listing.
//
// Returns:
//   - []catalog.Album: the page's albums.
//   - int: how many albums the listing holds.
//   - error: [ErrNoCopy], or the query failure.
func (c *Catalog) everyAlbum(
	ctx context.Context, tx *sql.Tx, query *catalog.AlbumQuery, order string,
) ([]catalog.Album, int, error) {
	gen, err := c.gen(ctx, tx, Albums)
	if err != nil {
		return nil, 0, err
	}

	key := albumListing{sort: query.Sort, reversed: query.Reversed}
	held := func() (int64, error) { return gen, nil }

	return c.albums.Page(held, key, query.Offset, query.Limit, func() ([]catalog.Album, error) {
		return store.Rows(ctx, tx, c.scanAlbum, `
			SELECT `+albumColumns+` FROM mirror_albums a
			WHERE a.source = ? AND a.gen = ?
			ORDER BY `+order, c.source, gen)
	})
}

// gen returns the generation the listings of a kind read.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the read whose snapshot the generation is read in.
//   - kind: the listing.
//
// Returns:
//   - int64: the generation.
//   - error: [ErrNoCopy] while the mirror holds no whole copy, or the query failure.
func (c *Catalog) gen(ctx context.Context, tx *sql.Tx, kind Kind) (int64, error) {
	var gen int64

	err := tx.QueryRowContext(ctx, heldGen, c.source, string(kind)).Scan(&gen)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, ErrNoCopy
	case err != nil:
		return 0, fmt.Errorf("read the copy's generation: %w", err)
	default:
		return gen, nil
	}
}

// narrowedAlbums returns one page of the albums of an artist, a genre or a decade.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the read the page belongs to.
//   - query: the page.
//   - order: the ORDER BY terms of the listing.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the listing holds.
//   - error: [ErrNoCopy], or the query failure.
func (c *Catalog) narrowedAlbums(
	ctx context.Context, tx *sql.Tx, query *catalog.AlbumQuery, order string,
) (catalog.Page[catalog.Album], error) {
	gen, err := c.gen(ctx, tx, Albums)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	filter, args := "a.source = ? AND a.gen = ?", []any{c.source, gen}

	if query.Artist != "" {
		filter, args = filter+" AND a.artist_ref = ?", append(args, query.Artist)
	}

	if query.Genre != "" {
		filter, args = filter+" AND a.genre = ?", append(args, query.Genre)
	}

	if query.Decade != 0 {
		filter += " AND a.year >= ? AND a.year < ?"

		args = append(args, query.Decade, query.Decade+catalog.DecadeYears)
	}

	var total int

	albums, err := store.Rows(ctx, tx, c.scanAlbum, `
		SELECT `+albumColumns+` FROM mirror_albums a
		WHERE `+filter+`
		ORDER BY `+order+`
		LIMIT ? OFFSET ?`, append(args, query.Limit, query.Offset)...)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err //nolint:wrapcheck // The caller names the listing.
	}

	err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM mirror_albums a WHERE "+filter, args...).Scan(&total)
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("count albums: %w", err)
	}

	return catalog.Page[catalog.Album]{Items: albums, Total: total}, nil
}

// scanAlbum reads one album row of the album columns.
//
// Parameters:
//   - rows: the rows, at the row to read.
//
// Returns:
//   - catalog.Album: the album, with the source's key.
//   - error: the read failure.
func (c *Catalog) scanAlbum(rows *sql.Rows) (catalog.Album, error) {
	var (
		album             catalog.Album
		ref               []byte
		durationMS, added int64
	)

	err := rows.Scan(&ref, &album.Artist, &album.ArtistRef, &album.Title, &album.Year, &album.Tracks,
		&durationMS, &album.Genre, &added)
	if err != nil {
		return catalog.Album{}, fmt.Errorf("read album: %w", err)
	}

	album.Source, album.Ref = c.source, string(ref)
	album.Duration, album.Added = time.Duration(durationMS)*time.Millisecond, timeOf(added)

	return album, nil
}

// timeOf returns the time an added column keeps.
//
// Parameters:
//   - added: the time in Unix nanoseconds, or 0 when unknown.
//
// Returns:
//   - [time.Time]: the time, or the zero time when unknown.
func timeOf(added int64) time.Time {
	if added == 0 {
		return time.Time{}
	}

	return time.Unix(0, added)
}
