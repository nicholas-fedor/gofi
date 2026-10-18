// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestTrackAt covers finding an indexed track by its path, with the format the scan read from
// its header, and reporting a path the index does not hold.
func TestTrackAt(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	want := byTitle(t, db, "Teardrop")

	found, err := TrackAt(t.Context(), db, want.Path)
	require.NoError(t, err)
	assert.Equal(t, want, found)
	assert.Equal(t, playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100}, found.Format())

	_, err = TrackAt(t.Context(), db, filepath.Join(root, "missing.flac"))
	require.ErrorIs(t, err, ErrNoTrack)
}

// TestCatalogItems covers turning the paths gofi play names into queue items, with indexed tags
// and the ref of the album the catalog files them under or, for files the index lacks, the file
// name and no album, and a closed store failing the lookup.
func TestCatalogItems(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	catalog := NewCatalog(db, sources.LocalKey)
	indexed := filepath.Join(root, "Massive Attack", "Mezzanine", "03 Teardrop.mp3")
	unindexed := filepath.Join(root, "elsewhere.flac")

	track, err := TrackAt(t.Context(), db, indexed)
	require.NoError(t, err)

	items, err := catalog.Items(t.Context(), []string{indexed, unindexed})
	require.NoError(t, err)
	assert.Equal(t, track.Item(), items[0], "an indexed file keeps its tags")
	assert.Equal(t, "Teardrop", items[0].Title)
	assert.Equal(t, track.Format(), items[0].Format, "an indexed file keeps its stream format")
	assert.NotZero(t, items[0].Format.SampleRate, "the scan read the stream header")
	assert.Equal(t, "Massive Attack\x1fMezzanine", items[0].AlbumRef, "an indexed file names its album")
	assert.Empty(t, items[1].AlbumRef, "a file outside the index has no album")
	assert.Equal(t, Item(unindexed), items[1], "a file outside the index is named after itself")

	require.NoError(t, db.Close())

	_, err = catalog.Items(t.Context(), []string{unindexed})
	require.Error(t, err, "a closed store fails the lookup")
}
