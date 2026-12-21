// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestSortNamesMigration covers migrating a database from the version before names sorted by keys.
//
// Each key starts out as its name, and every track has its tags read again by the next scan. The
// albums table keys each album too, and a server's copy keeps its rows with keys of their names.
func TestSortNamesMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_sort_names.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album_artist, album, gain_read)
		VALUES ('/m', CAST('/m/1' AS BLOB), 1, 5, 'flac', 'The Weight', 'The Band', '', 'Music from Big Pink', 1)`)
	exec(t, old, `
		INSERT INTO mirror_albums (source, gen, ref, who, artist_ref, album, year, tracks, duration_ms, genre, added)
		VALUES ('subsonic:1', 7, CAST('al-1' AS BLOB), 'The Band', 'ar-1', 'Stage Fright', 1970, 10, 1, 'Rock', 5)`)
	exec(t, old, `
		INSERT INTO mirror_tracks (gen, source, ref, title, artist, artist_ref, album, album_ref, year, duration_ms,
			codec, bit_depth, sample_rate, bitrate, disc, track_number, genre)
		VALUES (8, 'subsonic:1', CAST('t-1' AS BLOB), 'The Shape I''m In', 'The Band', 'ar-1', 'Stage Fright', 'al-1',
			1970, 1, 'FLAC', 16, 44100, 900, 1, 1, 'Rock')`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	// rows lists each query and the row it should read.
	rows := []struct {
		query string
		want  []string
	}{
		{
			query: `SELECT title_sort, artist_sort, album_sort, album_artist_sort, title_key, artist_key, album_key,
				album_artist_key, tags_read FROM tracks`,
			want: []string{"", "", "", "", "The Weight", "The Band", "Music from Big Pink", "", "0"},
		},
		{
			query: "SELECT who, album, who_key, album_key, tracks FROM albums",
			want:  []string{"The Band", "Music from Big Pink", "The Band", "Music from Big Pink", "1"},
		},
		{query: "SELECT who_key, album_key FROM mirror_albums", want: []string{"The Band", "Stage Fright"}},
		{
			query: "SELECT title_key, artist_key, album_key FROM mirror_tracks",
			want:  []string{"The Shape I'm In", "The Band", "Stage Fright"},
		},
	}

	for _, row := range rows {
		got := make([]string, len(row.want))
		targets := make([]any, len(got))

		for i := range got {
			targets[i] = &got[i]
		}

		require.NoError(t, db.Read().QueryRowContext(ctx, row.query).Scan(targets...))
		assert.Equal(t, row.want, got, row.query)
	}
}

// TestMirrorSortTitlesMigration covers migrating a database from the version before a server's copy
// kept the titles the server sorts by. The copies made before have none, so they are deleted with
// what the mirror said of them, and each server's lists are copied again.
func TestMirrorSortTitlesMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_mirror_sort_titles.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `
		INSERT INTO mirror_state (source, kind, gen, marker, digest, synced)
		VALUES ('subsonic:1', 'albums', 7, 'scan 1', '1/a', 100), ('subsonic:1', 'tracks', 8, 'scan 1', '1/a', 100)`)
	exec(t, old, `
		INSERT INTO mirror_albums (source, gen, ref, who, artist_ref, album, year, tracks, duration_ms, genre, added)
		VALUES ('subsonic:1', 7, CAST('al-1' AS BLOB), 'The Band', 'ar-1', 'Stage Fright', 1970, 10, 1, 'Rock', 5)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	assert.Contains(t, columns(t, db, "mirror_albums"), "album_sort")
	assert.Contains(t, columns(t, db, "mirror_tracks"), "title_sort")

	var rows int

	require.NoError(t, db.Read().QueryRowContext(ctx,
		"SELECT (SELECT COUNT(*) FROM mirror_albums) + (SELECT COUNT(*) FROM mirror_state)").Scan(&rows))
	assert.Zero(t, rows, "the copies are made again")
}
