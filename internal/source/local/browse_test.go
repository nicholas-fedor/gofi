// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// teardrop is the index row of an MP3 whose header declares its sample rate.
//
// Returns:
//   - indexRow: the row.
func teardrop() indexRow {
	return indexRow{
		path: "/music/Massive Attack/Mezzanine/03 Teardrop.mp3", title: "Teardrop", artist: "Massive Attack",
		album: "Mezzanine", albumArtist: "Massive Attack", genre: "Trip Hop", mtime: 300, durationMS: 330_000,
		discNo: 1, trackNo: 3, year: 1998, streamCodec: "MP3", sampleRate: 44_100,
	}
}

// TestTrackAt covers finding an indexed track by its path, with the format its header declares,
// and reporting a path the index does not hold.
func TestTrackAt(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	row := teardrop()
	insertRows(t, db, []indexRow{row})

	found, err := TrackAt(t.Context(), db, row.path)
	require.NoError(t, err)
	assert.Equal(t, row.path, found.Path)
	assert.Equal(t, "Teardrop", found.Title)
	assert.Equal(t, audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100}, found.Format())

	_, err = TrackAt(t.Context(), db, "/music/missing.flac")
	require.ErrorIs(t, err, ErrNoTrack)
}

// TestCatalogItems covers turning the paths gofi play names into queue items. An indexed file
// gets its tags and the ref of the album the catalog files it under. A file the index lacks gets
// its file name and no album. A closed store fails the lookup.
func TestCatalogItems(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	insertRows(t, db, []indexRow{teardrop()})

	catalog := NewCatalog(db, source.LocalKey)
	indexed, unindexed := teardrop().path, "/music/elsewhere.flac"

	track, err := TrackAt(t.Context(), db, indexed)
	require.NoError(t, err)

	items, err := catalog.Items(t.Context(), []string{indexed, unindexed})
	require.NoError(t, err)
	assert.Equal(t, track.Item(), items[0], "an indexed file keeps its tags")
	assert.Equal(t, "Teardrop", items[0].Title)
	assert.Equal(t, track.Format(), items[0].Format, "an indexed file keeps its stream format")
	assert.NotZero(t, items[0].Format.SampleRate, "the header's sample rate comes along")
	assert.Equal(t, "Massive Attack\x1fMezzanine", items[0].AlbumRef, "an indexed file names its album")
	assert.Empty(t, items[1].AlbumRef, "a file outside the index has no album")
	assert.Equal(t, Item(unindexed), items[1], "a file outside the index is named after itself")

	require.NoError(t, db.Close())

	_, err = catalog.Items(t.Context(), []string{unindexed})
	require.Error(t, err, "a closed store fails the lookup")
}
