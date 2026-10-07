// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// remoteTrack returns a song from a server.
//
// Parameters:
//   - ref: the song's server ID.
//   - title: the title.
//   - album: the album, by Massive Attack.
//
// Returns:
//   - Track: the track.
func remoteTrack(ref, title, album string) Track {
	return Track{
		ModTime: time.Unix(1_800_000_000, 0), Ref: ref, Title: title, Artist: "Massive Attack", Album: album,
		AlbumArtist: "Massive Attack", Codec: "flac", Duration: time.Minute, TrackNo: 1, Year: 1998,
	}
}

// addSource inserts a sources row the way accounts does, for the album label.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - int64: the source ID.
func addSource(t *testing.T, db *store.Store) int64 {
	t.Helper()

	var id int64

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		return tx.QueryRowContext(t.Context(), `INSERT INTO sources (kind, name, url, added, server)
			VALUES ('subsonic', 'home', 'https://music.example', 0, 'navidrome') RETURNING id`).Scan(&id)
	}))

	return id
}

// TestSyncSource covers remote songs joining the library under their source, a resync writing
// only what changed, a local rescan leaving them alone, and dropping them.
func TestSyncSource(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	id := addSource(t, db)
	ctx := t.Context()

	first := []Track{remoteTrack("a1", "Angel", "Mezzanine"), remoteTrack("b1", "Safe from Harm", "Blue Lines")}

	res, err := SyncSource(ctx, db, id, first)
	require.NoError(t, err)
	assert.Equal(t, SyncResult{Added: 2, Updated: 0, Removed: 0, Total: 2}, res)

	res, err = SyncSource(ctx, db, id, first)
	require.NoError(t, err)
	assert.Equal(t, SyncResult{Added: 0, Updated: 0, Removed: 0, Total: 2}, res, "nothing changed, nothing written")

	count, err := SourceCount(ctx, db, id)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	albums, err := Albums(ctx, db)
	require.NoError(t, err)

	keys := map[string]int64{}
	for _, album := range albums {
		keys[album.Title+"/"+album.Source] = album.SourceID
	}

	assert.Equal(t, id, keys["Blue Lines/navidrome:1"])
	assert.Equal(t, id, keys["Mezzanine/navidrome:1"], "the remote album is its own row")
	assert.Contains(t, keys, "Mezzanine/local", "the local album stays separate")

	tracks, err := AlbumTracks(ctx, db, id, "Massive Attack", "Mezzanine")
	require.NoError(t, err)
	require.Len(t, tracks, 1)
	assert.Equal(t, "a1", tracks[0].Ref)
	assert.Equal(t, id, tracks[0].SourceID)
	assert.Equal(t, RemotePath(id, "a1"), tracks[0].Path)

	renamed := remoteTrack("b1", "Safe From Harm", "Blue Lines")

	res, err = SyncSource(ctx, db, id, []Track{renamed})
	require.NoError(t, err)
	assert.Equal(t, SyncResult{Added: 0, Updated: 1, Removed: 1, Total: 1}, res)

	tracks, err = AlbumTracks(ctx, db, id, "Massive Attack", "Mezzanine")
	require.NoError(t, err)
	assert.Empty(t, tracks, "a resync drops songs the server no longer has")

	scan(t, db, root)

	tracks, err = AlbumTracks(ctx, db, id, "Massive Attack", "Blue Lines")
	require.NoError(t, err)
	assert.Len(t, tracks, 1, "a local rescan keeps remote songs")

	require.NoError(t, DropSource(ctx, db, id))

	tracks, err = AlbumTracks(ctx, db, id, "Massive Attack", "Blue Lines")
	require.NoError(t, err)
	assert.Empty(t, tracks)

	require.NoError(t, db.Close())
	_, err = SyncSource(ctx, db, id, nil)
	require.Error(t, err)

	_, err = SourceCount(ctx, db, id)
	require.Error(t, err)
}

// TestSourceKey covers the key of local files and of a remote source.
func TestSourceKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "local", SourceKey("navidrome", 0))
	assert.Equal(t, "navidrome:3", SourceKey("navidrome", 3))
	assert.Equal(t, "source:3/abc", RemotePath(3, "abc"))
}
