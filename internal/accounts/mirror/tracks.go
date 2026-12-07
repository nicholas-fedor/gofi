// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// trackListing names a listing of every track of the source in one order.
type trackListing struct {
	// sort is the order.
	sort catalog.TrackSort
	// reversed reports whether the order runs the other way.
	reversed bool
}

const (
	// listedTracks selects the tracks of a source's copy under the names the track orders sort by,
	// given the source and the generation.
	listedTracks = `(SELECT id, title, artist, album, disc AS disc_no, track_number AS track_no, duration_ms,
		ref AS path FROM mirror_tracks WHERE source = ? AND gen = ?) t`
	// trackRow lists the columns of a track row: the snapshot the store scans, then the genre.
	trackRow = store.TrackColumns + ", genre"
)

// AlbumTracks returns the tracks of an album, by disc, track number and title.
//
// Parameters:
//   - ctx: bounds the queries.
//   - album: the album's ref.
//
// Returns:
//   - []catalog.Track: the tracks, or none when the copy holds none for the album.
//   - error: [ErrNoCopy] while the mirror holds no copy of the tracks, or the query failure.
func (c *Catalog) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	var tracks []catalog.Track

	err := c.db.View(ctx, func(tx *sql.Tx) error {
		gen, err := c.gen(ctx, tx, Tracks)
		if err != nil {
			return err
		}

		tracks, err = store.Rows(ctx, tx, scanTrack, `
			SELECT `+trackRow+` FROM mirror_tracks
			WHERE source = ? AND gen = ? AND album_ref = ?
			ORDER BY disc, track_number, title COLLATE NOCASE, id`, c.source, gen, album)
		if err != nil {
			return fmt.Errorf("read tracks: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the tracks of an album of %s: %w", c.source, err)
	}

	return tracks, nil
}

// Tracks returns one page of the source's tracks in the query's order, either way. A copy does not
// keep when the server added each track, so it does not list by that.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the tracks, and how many the listing holds.
//   - error: [catalog.ErrBadListQuery], [catalog.ErrUnsupportedSort] for [catalog.TrackAdded],
//     [ErrNoCopy] while the mirror holds no copy of the tracks, or the query failure.
func (c *Catalog) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	err := catalog.CheckTrackQuery(query)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	if query.Sort == catalog.TrackAdded {
		return catalog.Page[catalog.Track]{},
			fmt.Errorf("%w: a copy keeps no %s order", catalog.ErrUnsupportedSort, query.Sort)
	}

	listed := catalog.Page[catalog.Track]{Items: nil, Total: 0}

	err = c.db.View(ctx, func(tx *sql.Tx) error {
		gen, pageErr := c.gen(ctx, tx, Tracks)
		if pageErr != nil {
			return pageErr
		}

		key := trackListing{sort: query.Sort, reversed: query.Reversed}
		held := func() (int64, error) { return gen, nil }

		ids, total, pageErr := c.tracks.Page(held, key, query.Offset, query.Limit, func() ([]int64, error) {
			return store.Rows(ctx, tx, func(rows *sql.Rows) (int64, error) {
				var id int64

				scanErr := rows.Scan(&id)

				return id, scanErr //nolint:wrapcheck // The wrap below names the listing.
			}, "SELECT t.id FROM "+listedTracks+" ORDER BY "+store.TrackOrderBy(&query), c.source, gen)
		})
		if pageErr != nil {
			return pageErr
		}

		listed.Total = total
		listed.Items, pageErr = tracksByID(ctx, tx, ids)

		return pageErr
	})
	if err != nil {
		return catalog.Page[catalog.Track]{}, fmt.Errorf("list the tracks of %s: %w", c.source, err)
	}

	return listed, nil
}

// scanTrack reads one track row: the snapshot the store scans, then the genre.
//
// Parameters:
//   - rows: the rows, at the row to read.
//
// Returns:
//   - catalog.Track: the track.
//   - error: the read failure.
func scanTrack(rows *sql.Rows) (catalog.Track, error) {
	var track catalog.Track

	scan := store.ScanTrack(&track)

	err := rows.Scan(append(scan.Dest(), &track.Genre)...)
	if err != nil {
		return catalog.Track{}, fmt.Errorf("read track: %w", err)
	}

	scan.Finish()

	return track, nil
}

// tracksByID reads the tracks with ids, in the order of ids.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the read the tracks are read in.
//   - ids: the tracks' ids.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the query failure.
func tracksByID(ctx context.Context, tx *sql.Tx, ids []int64) ([]catalog.Track, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}

	//nolint:gosec // The statement holds the mirror's own columns and one placeholder per id.
	rows, err := tx.QueryContext(ctx,
		"SELECT id, "+trackRow+" FROM mirror_tracks WHERE id IN (?"+strings.Repeat(", ?", len(ids)-1)+")", args...)
	if err != nil {
		return nil, fmt.Errorf("read tracks: %w", err)
	}

	defer func() { _ = rows.Close() }()

	found := make(map[int64]catalog.Track, len(ids))

	for rows.Next() {
		var (
			id    int64
			track catalog.Track
		)

		scan := store.ScanTrack(&track)

		err = rows.Scan(append([]any{&id}, append(scan.Dest(), &track.Genre)...)...)
		if err != nil {
			return nil, fmt.Errorf("read track: %w", err)
		}

		scan.Finish()

		found[id] = track
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read tracks: %w", err)
	}

	tracks := make([]catalog.Track, 0, len(ids))

	for _, id := range ids {
		if track, ok := found[id]; ok {
			tracks = append(tracks, track)
		}
	}

	return tracks, nil
}
