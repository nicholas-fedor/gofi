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

// ReplaceSource replaces every track of a remote source with tracks, in one transaction, so
// browsing never sees a half-synced source.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - sourceID: the source.
//   - tracks: the source's songs. Their SourceID, Root and Path are set here.
//
// Returns:
//   - error: the write failure.
func ReplaceSource(ctx context.Context, db *store.Store, sourceID int64, tracks []Track) error {
	root := RemotePath(sourceID, "")

	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE source_id = ?`, sourceID)
		if err != nil {
			return fmt.Errorf("clear source: %w", err)
		}

		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album, album_artist,
				genre, track_no, disc_no, year, duration_ms, source_id, ref)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (path) DO NOTHING`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer func() { _ = stmt.Close() }()

		for i := range tracks {
			track := &tracks[i]

			_, err = stmt.ExecContext(ctx, root, []byte(RemotePath(sourceID, track.Ref)), track.Size,
				track.ModTime.UnixNano(), track.Codec, track.Title, track.Artist, track.Album,
				track.AlbumArtist, track.Genre, track.TrackNo, track.DiscNo, track.Year,
				track.Duration.Milliseconds(), sourceID, track.Ref)
			if err != nil {
				return fmt.Errorf("save %s: %w", track.Ref, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("replace source tracks: %w", err)
	}

	return nil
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
	return ReplaceSource(ctx, db, sourceID, nil)
}
