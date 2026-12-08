// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

const (
	// listedArtist selects the tracks that file an album under a named artist. The artist
	// listing leaves out artists without albums, whose album listing would be empty. It also
	// leaves out the empty name, which [catalog.AlbumQuery] takes to mean every album.
	listedArtist = "a.album != '' AND a.who != ''"
)

// Artists returns one page of the local album artists in the query's order, either way: by name,
// by how many albums each has, or by its latest album. Names compare ignoring ASCII case, and
// then exactly, which also breaks the ties of the other orders. An artist is the album artist of
// an album, or its track artist when it has none, as [Catalog.Albums] files albums. Its ref is its
// name. Artists without an album are left out, and so are albums without any artist.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, each with its album count, and how many the
//     listing holds.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort], or the query failure.
func (c *Catalog) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	err := catalog.CheckArtistQuery(query)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	// The window count runs over the groups before LIMIT applies, so it counts the listing.
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT a.who, COUNT(*), COUNT(*) OVER ()
		FROM albums a
		WHERE `+listedArtist+`
		GROUP BY a.who
		ORDER BY `+store.ArtistOrderBy(&query)+`
		LIMIT ? OFFSET ?`, query.Limit, query.Offset)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, fmt.Errorf("list artists: %w", err)
	}

	var total int

	artists, err := c.collectArtists(rows, &total)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, fmt.Errorf("list artists: %w", err)
	}

	// A page past the end returns no row to read the count from.
	if len(artists) == 0 && query.Offset > 0 {
		total, err = c.countArtists(ctx)
		if err != nil {
			return catalog.Page[catalog.Artist]{}, err
		}
	}

	return catalog.Page[catalog.Artist]{Items: artists, Total: total}, nil
}

// Tracks returns one page of the local tracks, by their own artist, album, disc, track number
// and path. The order follows the artist each track shows rather than the album artist it is
// filed under. A track is listed even when it lacks an album, an artist or both. A track's ref is
// its file path, as in [Catalog.AlbumTracks].
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the tracks, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], or the query failure.
func (c *Catalog) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckTrackQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	var (
		tracks []local.Track
		total  int
	)

	// The page's ids come from the kept order of the listing, and its tracks are read by id in
	// the same snapshot. A page then costs the same at any depth and in any order.
	err = c.db.View(ctx, func(tx *sql.Tx) error {
		ids, count, pageErr := c.kept.trackPage(ctx, tx, &query)
		if pageErr != nil {
			return pageErr
		}

		total = count
		tracks, pageErr = tracksByID(ctx, tx, ids)

		return pageErr
	})
	if err != nil {
		return catalog.Page[catalog.Track]{}, fmt.Errorf("list tracks: %w", err)
	}

	return catalog.Page[catalog.Track]{Items: c.sourceTracks(tracks), Total: total}, nil
}

// collectArtists reads every artist row and closes the result set. Each row is an artist's name
// and album count, then the columns scanned into the extra destinations.
//
// Parameters:
//   - rows: the artist rows.
//   - extra: where to scan the columns that follow the artist's own.
//
// Returns:
//   - []catalog.Artist: the artists, in row order, each with its name as its ref.
//   - error: the read failure.
func (c *Catalog) collectArtists(rows *sql.Rows, extra ...any) ([]catalog.Artist, error) {
	defer rows.Close()

	var (
		artists []catalog.Artist
		artist  catalog.Artist
	)

	dest := append([]any{&artist.Name, &artist.Albums}, extra...)

	for rows.Next() {
		err := rows.Scan(dest...)
		if err != nil {
			return nil, fmt.Errorf("read artist: %w", err)
		}

		artist.Source = c.key
		artist.Ref = artist.Name
		artists = append(artists, artist)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read artist: %w", err)
	}

	return artists, nil
}

// countArtists returns how many artists the artist listing holds.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - int: the artist count.
//   - error: the query failure.
func (c *Catalog) countArtists(ctx context.Context) (int, error) {
	var total int

	err := c.db.Read().QueryRowContext(ctx, `SELECT COUNT(DISTINCT a.who) FROM albums a WHERE `+listedArtist).
		Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count artists: %w", err)
	}

	return total, nil
}
