// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

const (
	// listedArtist selects the tracks that file an album under a named artist. The artist
	// listing leaves out artists without albums, whose album listing would be empty, and the
	// empty name, which [sources.AlbumQuery] takes to mean every album.
	listedArtist = "t.album != '' AND " + albumArtist + " != ''"
	// trackTotal selects how many local tracks the index holds.
	trackTotal = "SELECT COUNT(*) FROM tracks"
	// trackOrder sorts tracks by their own artist, the one the Tracks view shows, and then by
	// album, each ignoring ASCII case and then by the exact name, so the tracks of an artist's
	// album stay together. Disc, track number and path follow, so every page of the listing is
	// stable.
	trackOrder = "t.artist COLLATE NOCASE, t.artist, t.album COLLATE NOCASE, t.album, t.disc_no, t.track_no, t.path"
)

// Artists returns one page of the local album artists, by name ignoring ASCII case and then
// by the exact name. An artist is the album artist of an album, or its track artist when it
// has none, as [Catalog.Albums] files albums, and its ref is its name. Artists without an
// album are left out, and so are albums without any artist.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the artists, each with its album count, and how many the
//     listing holds.
//   - error: [ErrBadListQuery], or the query failure.
func (c *Catalog) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	err := checkListQuery(query)
	if err != nil {
		return sources.Page[sources.Artist]{}, err
	}

	// The window count runs over the groups before LIMIT applies, so it counts the listing.
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT `+albumArtist+` AS who, COUNT(DISTINCT t.album), COUNT(*) OVER ()
		FROM tracks t
		WHERE `+listedArtist+`
		GROUP BY who
		ORDER BY who COLLATE NOCASE, who
		LIMIT ? OFFSET ?`, query.Limit, query.Offset)
	if err != nil {
		return sources.Page[sources.Artist]{}, fmt.Errorf("list artists: %w", err)
	}

	var total int

	artists, err := c.collectArtists(rows, &total)
	if err != nil {
		return sources.Page[sources.Artist]{}, fmt.Errorf("list artists: %w", err)
	}

	// A page past the end has no row to carry the count.
	if len(artists) == 0 && query.Offset > 0 {
		total, err = c.countArtists(ctx)
		if err != nil {
			return sources.Page[sources.Artist]{}, err
		}
	}

	return sources.Page[sources.Artist]{Items: artists, Total: total}, nil
}

// Tracks returns one page of the local tracks, by their own artist, album, disc, track number
// and path, so the order follows the artist each track shows rather than the album artist it is
// filed under. Tracks without an album or an artist are listed too. A track's ref is its file
// path, as in [Catalog.AlbumTracks].
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the tracks, and how many the listing holds.
//   - error: [ErrBadListQuery], or the query failure.
func (c *Catalog) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	err := checkListQuery(query)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	// The count is a subquery rather than a window, so SQLite keeps only the rows up to the end
	// of the page while it sorts. The subquery runs once, in the same read as the page.
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+`, (`+trackTotal+`)
		FROM tracks t
		ORDER BY `+trackOrder+`
		LIMIT ? OFFSET ?`, query.Limit, query.Offset)
	if err != nil {
		return sources.Page[sources.Track]{}, fmt.Errorf("list tracks: %w", err)
	}

	var total int

	tracks, err := collectTracks(rows, &total)
	if err != nil {
		return sources.Page[sources.Track]{}, fmt.Errorf("list tracks: %w", err)
	}

	// A page past the end has no row to carry the count.
	if len(tracks) == 0 && query.Offset > 0 {
		total, err = c.countTracks(ctx)
		if err != nil {
			return sources.Page[sources.Track]{}, err
		}
	}

	return sources.Page[sources.Track]{Items: c.sourceTracks(tracks), Total: total}, nil
}

// collectArtists reads every artist row and closes rows. A row holds an artist's name and
// album count, then the columns extra scans into.
//
// Parameters:
//   - rows: the artist rows.
//   - extra: where to scan the columns that follow the artist's own.
//
// Returns:
//   - []sources.Artist: the artists, in row order, each with its name as its ref.
//   - error: the read failure.
func (c *Catalog) collectArtists(rows *sql.Rows, extra ...any) ([]sources.Artist, error) {
	defer rows.Close()

	var (
		artists []sources.Artist
		artist  sources.Artist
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

	err := c.db.Read().QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT `+albumArtist+`) FROM tracks t WHERE `+listedArtist).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count artists: %w", err)
	}

	return total, nil
}

// countTracks returns how many tracks the track listing holds.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - int: the track count.
//   - error: the query failure.
func (c *Catalog) countTracks(ctx context.Context) (int, error) {
	var total int

	err := c.db.Read().QueryRowContext(ctx, trackTotal).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count tracks: %w", err)
	}

	return total, nil
}

// checkListQuery refuses a page that no listing has.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadListQuery] for a negative offset or a limit below 1, or nil.
func checkListQuery(query sources.ListQuery) error {
	if query.Offset < 0 || query.Limit < 1 {
		return fmt.Errorf("%w: offset %d, limit %d", ErrBadListQuery, query.Offset, query.Limit)
	}

	return nil
}
