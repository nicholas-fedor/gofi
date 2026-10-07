// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// SyncResult counts what a sync changed in the library.
type SyncResult struct {
	// Added counts songs new to the library.
	Added int
	// Updated counts songs whose details changed.
	Updated int
	// Removed counts songs the server no longer has.
	Removed int
	// Total counts the source's songs after the sync.
	Total int
}

// remoteDetails is what a sync compares to tell whether a stored song changed.
type remoteDetails struct {
	// title, artist, album, albumArtist, genre and codec are the song's tags.
	title, artist, album, albumArtist, genre, codec string
	// size, mtime and durationMS are the file size, added time and length.
	size, mtime, durationMS int64
	// trackNo, discNo and year are the song's numbers.
	trackNo, discNo, year int
}

// LocalSource names local files as a source.
const LocalSource = "local"

// SourceKey names a source in queue items and the interface: [LocalSource], or the server
// software, or the source kind when the server did not say, then a colon and the source ID.
//
// Parameters:
//   - label: the server software or source kind, such as navidrome.
//   - sourceID: the source ID, or 0 for local files.
//
// Returns:
//   - string: such as "navidrome:3", or "local".
func SourceKey(label string, sourceID int64) string {
	if sourceID == 0 {
		return LocalSource
	}

	return label + ":" + strconv.FormatInt(sourceID, 10)
}

// RemotePath returns the path a remote track is stored under, which keeps paths unique.
//
// Parameters:
//   - sourceID: the source ID.
//   - ref: the song's ID on its server.
//
// Returns:
//   - string: such as "source:3/abc".
func RemotePath(sourceID int64, ref string) string {
	return "source:" + strconv.FormatInt(sourceID, 10) + "/" + ref
}

// SyncSource makes the library hold exactly tracks for a remote source, in one transaction so
// browsing never sees a half-synced source. Only what changed is written, so syncing an
// unchanged server touches almost nothing.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - sourceID: the source.
//   - tracks: the source's songs. Their SourceID, Root and Path are set here.
//
// Returns:
//   - SyncResult: what changed.
//   - error: the write failure.
func SyncSource(ctx context.Context, db *store.Store, sourceID int64, tracks []Track) (SyncResult, error) {
	var res SyncResult

	err := db.Write(ctx, func(tx *sql.Tx) error {
		stored, err := storedDetails(ctx, tx, sourceID)
		if err != nil {
			return err
		}

		res, err = applySync(ctx, tx, sourceID, tracks, stored)

		return err
	})
	if err != nil {
		return SyncResult{}, fmt.Errorf("sync source tracks: %w", err)
	}

	return res, nil
}

// SourceCount returns how many songs the library holds for a remote source.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - sourceID: the source.
//
// Returns:
//   - int: the count.
//   - error: the query failure.
func SourceCount(ctx context.Context, db *store.Store, sourceID int64) (int, error) {
	var count int

	err := db.Read().QueryRowContext(ctx, `SELECT count(*) FROM tracks WHERE source_id = ?`, sourceID).
		Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count source songs: %w", err)
	}

	return count, nil
}

// DropSource removes every track of a remote source.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - sourceID: the source.
//
// Returns:
//   - error: the write failure.
func DropSource(ctx context.Context, db *store.Store, sourceID int64) error {
	_, err := SyncSource(ctx, db, sourceID, nil)

	return err
}

// applySync inserts new songs, updates changed ones and deletes the ones the server dropped.
//
// Parameters:
//   - ctx: bounds the statements.
//   - tx: the transaction.
//   - sourceID: the source.
//   - tracks: the source's songs now.
//   - stored: the details already stored, by ref. Entries are removed as songs are seen.
//
// Returns:
//   - SyncResult: what changed.
//   - error: the statement failure.
func applySync(
	ctx context.Context, tx *sql.Tx, sourceID int64, tracks []Track, stored map[string]remoteDetails,
) (SyncResult, error) {
	upsert, err := tx.PrepareContext(ctx, `
		INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album, album_artist,
			genre, track_no, disc_no, year, duration_ms, source_id, ref)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (path) DO UPDATE SET
			size = excluded.size, mtime = excluded.mtime, codec = excluded.codec,
			title = excluded.title, artist = excluded.artist, album = excluded.album,
			album_artist = excluded.album_artist, genre = excluded.genre,
			track_no = excluded.track_no, disc_no = excluded.disc_no, year = excluded.year,
			duration_ms = excluded.duration_ms`)
	if err != nil {
		return SyncResult{}, fmt.Errorf("prepare: %w", err)
	}

	defer func() { _ = upsert.Close() }()

	root := RemotePath(sourceID, "")
	res := SyncResult{Added: 0, Updated: 0, Removed: 0, Total: 0}

	for i := range tracks {
		track := &tracks[i]
		details := detailsOf(track)

		before, known := stored[track.Ref]
		if known {
			delete(stored, track.Ref)
		}

		if known && before == details {
			continue
		}

		_, err = upsert.ExecContext(ctx, root, []byte(RemotePath(sourceID, track.Ref)), details.size,
			details.mtime, details.codec, details.title, details.artist, details.album,
			details.albumArtist, details.genre, details.trackNo, details.discNo, details.year,
			details.durationMS, sourceID, track.Ref)
		if err != nil {
			return SyncResult{}, fmt.Errorf("save %s: %w", track.Ref, err)
		}

		if known {
			res.Updated++
		} else {
			res.Added++
		}
	}

	res.Removed, err = removeStale(ctx, tx, sourceID, stored)
	if err != nil {
		return SyncResult{}, err
	}

	res.Total = len(tracks)

	return res, nil
}

// removeStale deletes the songs a server no longer has.
//
// Parameters:
//   - ctx: bounds the statements.
//   - tx: the transaction.
//   - sourceID: the source.
//   - stale: the stored songs the sync did not see, by ref.
//
// Returns:
//   - int: how many songs were deleted.
//   - error: the statement failure.
func removeStale(ctx context.Context, tx *sql.Tx, sourceID int64, stale map[string]remoteDetails) (int, error) {
	for ref := range stale {
		_, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE path = ?`, []byte(RemotePath(sourceID, ref)))
		if err != nil {
			return 0, fmt.Errorf("remove %s: %w", ref, err)
		}
	}

	return len(stale), nil
}

// storedDetails loads the details of a source's stored songs.
//
// Parameters:
//   - ctx: bounds the query.
//   - tx: the transaction.
//   - sourceID: the source.
//
// Returns:
//   - map[string]remoteDetails: the details by ref.
//   - error: the query failure.
func storedDetails(ctx context.Context, tx *sql.Tx, sourceID int64) (map[string]remoteDetails, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT ref, title, artist, album, album_artist, genre, codec, size, mtime, duration_ms,
			track_no, disc_no, year
		FROM tracks WHERE source_id = ?`, sourceID)
	if err != nil {
		return nil, fmt.Errorf("load stored songs: %w", err)
	}

	defer func() { _ = rows.Close() }()

	stored := map[string]remoteDetails{}

	for rows.Next() {
		var (
			ref     string
			details remoteDetails
		)

		err = rows.Scan(&ref, &details.title, &details.artist, &details.album, &details.albumArtist,
			&details.genre, &details.codec, &details.size, &details.mtime, &details.durationMS,
			&details.trackNo, &details.discNo, &details.year)
		if err != nil {
			return nil, fmt.Errorf("load stored songs: %w", err)
		}

		stored[ref] = details
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("load stored songs: %w", err)
	}

	return stored, nil
}

// detailsOf returns the details a sync compares for a track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - remoteDetails: the details, as they are stored.
func detailsOf(track *Track) remoteDetails {
	return remoteDetails{
		title: track.Title, artist: track.Artist, album: track.Album, albumArtist: track.AlbumArtist,
		genre: track.Genre, codec: track.Codec, size: track.Size, mtime: track.ModTime.UnixNano(),
		durationMS: track.Duration.Milliseconds(), trackNo: track.TrackNo, discNo: track.DiscNo,
		year: track.Year,
	}
}
