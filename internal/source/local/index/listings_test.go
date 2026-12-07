// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"database/sql"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// listedRows is how many tracks the listing tests index: 30 albums of 10 tracks, by 3 artists.
const listedRows = 300

// newListedCatalog returns a catalog over an index of 300 tracks, with its store.
//
// Parameters:
//   - t: the test, which owns the store.
//
// Returns:
//   - *Catalog: the catalog.
//   - *store.Store: the store.
func newListedCatalog(t *testing.T) (*Catalog, *store.Store) {
	t.Helper()

	db := newStore(t)
	insertRows(t, db, benchRows(listedRows))

	return NewCatalog(db, testKey), db
}

// change runs one statement that changes the index.
//
// Parameters:
//   - t: the test, failed when the statement fails.
//   - db: the store.
//   - statement: the statement.
//   - args: the statement's arguments.
func change(t *testing.T, db *store.Store, statement string, args ...any) {
	t.Helper()

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), statement, args...)

		return err
	}))
}

// versionOf returns the index's listing version.
//
// Parameters:
//   - t: the test, failed when the query fails.
//   - db: the store.
//
// Returns:
//   - int64: the version.
func versionOf(t *testing.T, db *store.Store) int64 {
	t.Helper()

	var version int64

	require.NoError(t, db.Read().QueryRowContext(t.Context(), listingVersion).Scan(&version))

	return version
}

// TestTrackPagesMatchTheIndex covers every track order, both ways: each page the catalog serves
// from its kept order holds the tracks a query of the index gives for the same page, at the start,
// the middle and the end of the listing. A page past the end holds none and still counts the
// listing.
func TestTrackPagesMatchTheIndex(t *testing.T) {
	t.Parallel()

	c, db := newListedCatalog(t)

	for sort := catalog.TrackArtist; sort <= catalog.TrackLength; sort++ {
		for _, reversed := range []bool{false, true} {
			for _, offset := range []int{0, 7, 150, listedRows - 20, listedRows + 5} {
				query := catalog.TrackQuery{Offset: offset, Limit: 25, Sort: sort, Reversed: reversed}

				want, err := store.Rows(t.Context(), db.Read(), func(rows *sql.Rows) (string, error) {
					var path string

					return path, rows.Scan(&path)
				}, "SELECT t.path FROM tracks t ORDER BY "+trackOrderBy(&query)+" LIMIT ? OFFSET ?", query.Limit, offset)
				require.NoError(t, err)

				got, err := c.Tracks(t.Context(), query)
				require.NoError(t, err)

				paths := make([]string, 0, len(got.Items))
				for i := range got.Items {
					paths = append(paths, got.Items[i].Ref)
				}

				assert.Equal(t, listedRows, got.Total, "%v reversed %v at %d", sort, reversed, offset)
				assert.ElementsMatch(t, want, paths, "%v reversed %v at %d", sort, reversed, offset)
				assert.Len(t, paths, len(want))

				if len(want) > 0 {
					assert.Equal(t, want, paths, "%v reversed %v at %d", sort, reversed, offset)
				}
			}
		}
	}
}

// TestAlbumPagesMatchTheIndex covers every album order, both ways: each page of the listing of
// every album, which the catalog keeps, holds the albums a query of the index gives.
func TestAlbumPagesMatchTheIndex(t *testing.T) {
	t.Parallel()

	c, db := newListedCatalog(t)

	for _, sort := range albumSorts() {
		for _, reversed := range []bool{false, true} {
			for _, offset := range []int{0, 11, 25, 40} {
				query := catalog.AlbumQuery{Offset: offset, Limit: 10, Sort: sort, Reversed: reversed}

				order, err := albumOrderBy(&query)
				require.NoError(t, err)

				want, err := store.Rows(t.Context(), db.Read(), func(rows *sql.Rows) (string, error) {
					var title string

					return title, rows.Scan(&title)
				}, "SELECT a.album FROM albums a WHERE a.album != '' ORDER BY "+order+" LIMIT ? OFFSET ?", query.Limit, offset)
				require.NoError(t, err)

				got, err := c.Albums(t.Context(), query)
				require.NoError(t, err)

				var titles []string
				for i := range got.Items {
					titles = append(titles, got.Items[i].Title)
				}

				assert.Equal(t, listedRows/10, got.Total)
				assert.Equal(t, want, titles, "%v reversed %v at %d", sort, reversed, offset)
			}
		}
	}
}

// TestListingsFollowTheIndex covers the kept listings after the index changes: a track added,
// renamed or removed shows in the next page, and so does its album. A change to what no listing
// shows, such as a track's bit depth, leaves the listing version as it is.
func TestListingsFollowTheIndex(t *testing.T) {
	t.Parallel()

	c, db := newListedCatalog(t)
	byTitle := catalog.TrackQuery{Offset: 0, Limit: 3, Sort: catalog.TrackTitle, Reversed: false}

	first, err := c.Tracks(t.Context(), byTitle)
	require.NoError(t, err)
	require.Equal(t, "Track 1", first.Items[0].Title)

	insertRows(t, db, []indexRow{{
		path: "/music/new/A New Album/01 Aardvark.flac", title: "Aardvark", artist: "New", album: "A New Album",
		albumArtist: "New", genre: "Rock", mtime: 1, durationMS: 1000, discNo: 1, trackNo: 1, year: 2000,
	}})

	added, err := c.Tracks(t.Context(), byTitle)
	require.NoError(t, err)
	assert.Equal(t, "Aardvark", added.Items[0].Title, "the new track shows")
	assert.Equal(t, listedRows+1, added.Total)

	albums, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, "A New Album", albums.Items[0].Title, "and so does its album")

	change(t, db, "UPDATE tracks SET title = 'Zebra' WHERE title = 'Aardvark'")

	renamed, err := c.Tracks(t.Context(), byTitle)
	require.NoError(t, err)
	assert.Equal(t, "Track 1", renamed.Items[0].Title, "the renamed track moved")

	before := versionOf(t, db)
	change(t, db, "UPDATE tracks SET bit_depth = 24, sample_rate = 96000 WHERE title = 'Zebra'")
	change(t, db, "UPDATE tracks SET title = title WHERE title = 'Zebra'")
	assert.Equal(t, before, versionOf(t, db), "no listing shows the change")

	change(t, db, "DELETE FROM tracks WHERE title = 'Zebra'")
	assert.Greater(t, versionOf(t, db), before)

	removed, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, listedRows, removed.Total, "the removed track is gone")
}

// TestListingsKeepTwo covers the kept listings holding the 2 orders last asked for, the latest
// first, so a third order drops the one asked for longest ago.
func TestListingsKeepTwo(t *testing.T) {
	t.Parallel()

	c, _ := newListedCatalog(t)

	for _, sort := range []catalog.TrackSort{catalog.TrackArtist, catalog.TrackTitle, catalog.TrackArtist, catalog.TrackLength} {
		_, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1, Sort: sort})
		require.NoError(t, err)
	}

	require.Len(t, c.kept.tracks, keptListings)
	assert.Equal(t, trackListing{sort: catalog.TrackLength, reversed: false}, c.kept.tracks[0].key)
	assert.Equal(t, trackListing{sort: catalog.TrackArtist, reversed: false}, c.kept.tracks[1].key)
	assert.Len(t, c.kept.tracks[0].rows, listedRows)
}

// TestListingsWhileScanning covers pages read while the index changes: each page holds the tracks
// of one snapshot of the index, never fewer than the page asks for, and no read fails.
func TestListingsWhileScanning(t *testing.T) {
	t.Parallel()

	c, db := newListedCatalog(t)

	var (
		wg sync.WaitGroup
		// failed and short hold each reader's first failure and how many of its pages came short.
		failed [4]error
		short  [4]int
	)

	for reader := range 4 {
		wg.Go(func() {
			for i := range 50 {
				sort := catalog.TrackSort((reader + i) % 5)

				got, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 100, Limit: 20, Sort: sort})
				if err != nil {
					failed[reader] = err

					return
				}

				if len(got.Items) != 20 {
					short[reader]++
				}
			}
		})
	}

	for i := range 40 {
		change(t, db, "UPDATE tracks SET title = ? WHERE id = ?", fmt.Sprintf("Retitled %d", i), i+1)
		change(t, db, "DELETE FROM tracks WHERE id = ?", listedRows-i)
	}

	wg.Wait()

	for reader := range 4 {
		require.NoError(t, failed[reader])
		assert.Zero(t, short[reader], "a page of one snapshot is whole")
	}
}
