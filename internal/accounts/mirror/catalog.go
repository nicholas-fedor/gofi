// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// albumListing names a listing of every album of the source in one order.
type albumListing struct {
	// sort is the order.
	sort catalog.AlbumSort
	// reversed reports whether the order runs the other way.
	reversed bool
}

// copyVersion is the version of the listings read from a copy.
type copyVersion struct {
	// gen is the generation of the copy.
	gen int64
	// keyed is how often the names in the copies were keyed again.
	keyed int64
}

// checkVersion is the version of the listings that are read from the server and kept until its albums are read
// again.
type checkVersion struct {
	// gen is the generation of the album copy.
	gen int64
	// confirmed is how often the albums of any server were found to be as its copy has them.
	confirmed int64
}

// Catalog lists one source's albums, artists, and tracks from the mirror's copies, a page at a
// time, in the orders the local files list in.
//
// Its artists are the album artists of its albums. It keeps the order of each listing last asked
// for. That makes a page cost the same at any depth.
//
// Every listing fails with [ErrNoCopy] while the mirror has no whole copy to list from. The albums
// of a genre or a decade fail the same way, since the server narrows them by its own rules. The
// albums of an artist fail too when no album of the copy is filed under them.
//
// It is safe for concurrent use.
type Catalog struct {
	// db is the open store.
	db *store.Store
	// from is the source, with the revision whose copies it lists.
	from source.Origin
	// keyed counts how often the names in the copies were keyed again, which changes the order of the kept
	// listings.
	keyed *atomic.Int64
	// confirmed counts how often the albums of any server were found to be as its copy has them.
	confirmed *atomic.Int64
	// tracks holds the ids of the tracks of the track listings last asked for.
	tracks catalog.Kept[copyVersion, trackListing, int64]
	// albums holds the albums of the album listings last asked for.
	albums catalog.Kept[copyVersion, albumListing, catalog.Album]
}

const (
	// listedAlbums selects the albums of a source's copy under the names the album orders sort by,
	// given the source and the generation.
	//
	// Its added column is an album's place in the copy. The copy was written in the server's own
	// order of its newest albums. That makes the order by when an album was added the server's own,
	// whatever times the server gives.
	listedAlbums = `(SELECT ref, who, who_key, artist_ref, album, album_key, year, tracks, duration_ms, genre,
		added AS added_at, -id AS added FROM mirror_albums WHERE source = ? AND gen = ?) a`
	// albumColumns lists the columns of an album row, in the order the album scan reads them.
	albumColumns = "a.ref, a.who, a.artist_ref, a.album, a.year, a.tracks, a.duration_ms, a.genre, a.added_at"
)

// Albums returns one page of the source's albums in the query's order, either way, or of the
// albums of one album artist.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the listing holds.
//   - error: [catalog.ErrBadAlbumQuery], [catalog.ErrUnsupportedSort] for an order a copy cannot
//     list in, such as by plays, [ErrNoCopy] for a listing the copy cannot answer, or the query
//     failure.
func (c *Catalog) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	order, err := store.AlbumOrderBy(&query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err //nolint:wrapcheck // It names the order.
	}

	if query.Genre != "" || query.Decade != 0 {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("%w by genre or decade", ErrNoCopy)
	}

	var listed catalog.Page[catalog.Album]

	// The count is read before the rows. Rows read as they are keyed again are then read once more.
	keyed := c.keyed.Load()

	err = c.db.View(ctx, func(tx *sql.Tx) error {
		var pageErr error

		if query.Artist == "" {
			listed.Items, listed.Total, pageErr = c.everyAlbum(ctx, tx, &query, order, keyed)

			return pageErr
		}

		listed, pageErr = c.artistAlbums(ctx, tx, &query, order)

		return pageErr
	})
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("list the albums of %s: %w", c.from.Key, err)
	}

	return listed, nil
}

// Artists returns one page of the artists the source's albums credit in the query's order, either
// way, each with how many albums it has.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], [ErrNoCopy] while the mirror has no copy of the albums,
//     or the query failure.
func (c *Catalog) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckArtistQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	listed := catalog.Page[catalog.Artist]{Items: nil, Total: 0, Skipped: 0}

	err = c.db.View(ctx, func(tx *sql.Tx) error {
		gen, genErr := c.gen(ctx, tx, Albums)
		if genErr != nil {
			return genErr
		}

		// The window count runs over the groups before LIMIT applies, so it counts the listing.
		//nolint:gosec // The order is one of the store's own ORDER BY terms.
		rows, queryErr := tx.QueryContext(ctx, `
			SELECT a.artist_ref, a.who, COUNT(*), COUNT(*) OVER ()
			FROM `+listedAlbums+`
			WHERE a.artist_ref != ''
			GROUP BY a.artist_ref
			ORDER BY `+store.ArtistOrderBy(&query)+`
			LIMIT ? OFFSET ?`, c.from.Key, gen, query.Limit, query.Offset)
		if queryErr != nil {
			return queryErr //nolint:wrapcheck // The wrap below names the listing.
		}

		defer func() { _ = rows.Close() }()

		for rows.Next() {
			artist := catalog.Artist{Source: c.from.Key, Ref: "", Name: "", Albums: 0}

			scanErr := rows.Scan(&artist.Ref, &artist.Name, &artist.Albums, &listed.Total)
			if scanErr != nil {
				return scanErr //nolint:wrapcheck // The wrap below names the listing.
			}

			listed.Items = append(listed.Items, artist)
		}

		if rows.Err() != nil || len(listed.Items) > 0 || query.Offset == 0 {
			return rows.Err()
		}

		// A page past the end has no row with the count.
		return tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT a.artist_ref) FROM mirror_albums a
			WHERE a.source = ? AND a.gen = ? AND a.artist_ref != ''`, c.from.Key, gen).Scan(&listed.Total)
	})
	if err != nil {
		return catalog.Page[catalog.Artist]{}, fmt.Errorf("list the artists of %s: %w", c.from.Key, err)
	}

	return listed, nil
}

// artistAlbums returns one page of the albums filed under one album artist.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the read the page belongs to.
//   - query: the page, whose Artist is the artist's ref.
//   - order: the ORDER BY terms of the listing.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the listing holds.
//   - error: [ErrNoCopy] or the query failure. An artist no album of the copy is filed under also
//     gives [ErrNoCopy].
func (c *Catalog) artistAlbums(
	ctx context.Context, tx *sql.Tx, query *catalog.AlbumQuery, order string,
) (catalog.Page[catalog.Album], error) {
	gen, err := c.gen(ctx, tx, Albums)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	var total int

	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM mirror_albums a
		WHERE a.source = ? AND a.gen = ? AND a.artist_ref = ?`, c.from.Key, gen, query.Artist).Scan(&total)
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("count albums: %w", err)
	}

	// The copy knows the album artists alone. The server lists what any other artist appears on.
	if total == 0 {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("%w of the artist's albums", ErrNoCopy)
	}

	albums, err := store.Rows(ctx, tx, c.scanAlbum, `
		SELECT `+albumColumns+` FROM `+listedAlbums+`
		WHERE a.artist_ref = ?
		ORDER BY `+order+`
		LIMIT ? OFFSET ?`, c.from.Key, gen, query.Artist, query.Limit, query.Offset)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err //nolint:wrapcheck // The caller names the listing.
	}

	return catalog.Page[catalog.Album]{Items: albums, Total: total, Skipped: 0}, nil
}

// checked returns a version that changes each time the source's albums are copied, or found to be as the copy has
// them. It also changes when another source's albums are found so.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - checkVersion: the version.
//   - error: [ErrNoCopy] while the mirror has no whole copy of the albums, or the query failure.
func (c *Catalog) checked(ctx context.Context) (checkVersion, error) {
	version := checkVersion{gen: 0, confirmed: c.confirmed.Load()}

	err := c.db.View(ctx, func(tx *sql.Tx) error {
		var genErr error

		version.gen, genErr = c.gen(ctx, tx, Albums)

		return genErr
	})
	if err != nil {
		return checkVersion{}, fmt.Errorf("read the copy of %s: %w", c.from.Key, err)
	}

	return version, nil
}

// everyAlbum returns one page of a listing of every album of the source, from the kept listing.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the read the page belongs to.
//   - query: the page, of a listing no artist, genre, or decade narrows.
//   - order: the ORDER BY terms of the listing.
//   - keyed: how often the names were keyed again before the read began.
//
// Returns:
//   - []catalog.Album: the page's albums.
//   - int: how many albums the listing holds.
//   - error: [ErrNoCopy], or the query failure.
func (c *Catalog) everyAlbum(
	ctx context.Context, tx *sql.Tx, query *catalog.AlbumQuery, order string, keyed int64,
) ([]catalog.Album, int, error) {
	gen, err := c.gen(ctx, tx, Albums)
	if err != nil {
		return nil, 0, err
	}

	key := albumListing{sort: query.Sort, reversed: query.Reversed}
	version := func() (copyVersion, error) { return copyVersion{gen: gen, keyed: keyed}, nil }

	return c.albums.Page(version, key, query.Offset, query.Limit, func() ([]catalog.Album, error) {
		return store.Rows(ctx, tx, c.scanAlbum, `
			SELECT `+albumColumns+` FROM `+listedAlbums+`
			ORDER BY `+order, c.from.Key, gen)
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
//   - error: [ErrNoCopy] while the mirror has no whole copy, or the query failure.
func (c *Catalog) gen(ctx context.Context, tx *sql.Tx, kind Kind) (int64, error) {
	var gen int64

	err := tx.QueryRowContext(ctx, listedGen, c.from.Key, string(kind), c.from.Revision).Scan(&gen)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, ErrNoCopy
	case err != nil:
		return 0, fmt.Errorf("read the copy's generation: %w", err)
	default:
		return gen, nil
	}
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

	album.Source, album.Ref = c.from.Key, string(ref)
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
