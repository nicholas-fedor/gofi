// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestRereadTagsMigration covers migrating a database from the version before the tags of MP3 and MP4 files
// were read in full. The files with Vorbis comments count as read, unless they have no year or the year 1 of
// a date that did not parse. The next scan reads the tags of the others again. Each track keeps its tags until then.
func TestRereadTagsMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "gofi.db")
	version := shippedVersion(t, "_reread_tags.sql")

	old, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version-1)})
	require.NoError(t, err)
	exec(t, old, `INSERT INTO tracks (id, root, path, size, mtime, codec, title, year, tags_read) VALUES
		(1, '/music', CAST('/music/1.flac' AS BLOB), 10, 5, 'flac', 'One', 2006, 1),
		(2, '/music', CAST('/music/2.m4a' AS BLOB), 10, 5, 'ffmpeg', 'Two', 2006, 1),
		(3, '/music', CAST('/music/3.mp3' AS BLOB), 10, 5, 'mp3', 'Three', 2006, 1),
		(4, '/music', CAST('/music/4.opus' AS BLOB), 10, 5, 'opus', 'Four', 2006, 1),
		(5, '/music', CAST('/music/5.opus' AS BLOB), 10, 5, 'opus', 'Five', 1, 1),
		(6, '/music', CAST('/music/6.ogg' AS BLOB), 10, 5, 'vorbis', 'Six', 0, 1)`)
	require.NoError(t, old.Close())

	db, err := store.Open(ctx, file, store.Options{Migrations: shippedUpTo(t, version)})
	require.NoError(t, err)

	defer db.Close()

	var read, titles string
	require.NoError(t, db.Read().QueryRowContext(ctx, `
		SELECT group_concat(tags_read, ' ' ORDER BY id), group_concat(title, ' ' ORDER BY id) FROM tracks WHERE size = 10`,
	).Scan(&read, &titles))
	assert.Equal(t, "1 0 0 1 0 0", read)
	assert.Equal(t, "One Two Three Four Five Six", titles)
}
