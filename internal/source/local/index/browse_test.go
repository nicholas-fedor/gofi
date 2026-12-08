// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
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
// and reporting a path that is not in the index.
func TestTrackAt(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	row := teardrop()
	insertRows(t, db, []indexRow{row})

	found, err := trackAt(t.Context(), db, row.path)
	require.NoError(t, err)
	assert.Equal(t, row.path, found.Path)
	assert.Equal(t, "Teardrop", found.Title)
	assert.Equal(t, audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100}, found.Format())

	_, err = trackAt(t.Context(), db, "/music/missing.flac")
	require.ErrorIs(t, err, errNoTrack)
}

// TestCatalogFileTracks covers turning the paths passed to gofi play into tracks. An indexed
// file gets its tags and the ref of the album the catalog files it under. A file the index lacks
// gets its file name and no album. A closed store fails the lookup.
func TestCatalogFileTracks(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	insertRows(t, db, []indexRow{teardrop()})

	catalog := NewCatalog(db, source.LocalKey)
	indexed, unindexed := teardrop().path, "/music/elsewhere.flac"

	track, err := trackAt(t.Context(), db, indexed)
	require.NoError(t, err)

	tracks, err := catalog.FileTracks(t.Context(), []string{indexed, unindexed})
	require.NoError(t, err)
	assert.Equal(t, track.AsTrack(), tracks[0], "an indexed file keeps its tags")
	assert.Equal(t, "Teardrop", tracks[0].Title)
	assert.Equal(t, track.Format(), tracks[0].Format, "an indexed file keeps its stream format")
	assert.NotZero(t, tracks[0].Format.SampleRate, "the header's sample rate comes along")
	assert.Equal(t, "Massive Attack\x1fMezzanine", tracks[0].AlbumRef, "an indexed file names its album")
	assert.Empty(t, tracks[1].AlbumRef, "a file outside the index has no album")
	assert.Equal(t, local.FileTrack(unindexed), tracks[1], "a file outside the index is named after itself")

	require.NoError(t, db.Close())

	_, err = catalog.FileTracks(t.Context(), []string{unindexed})
	require.Error(t, err, "a closed store fails the lookup")
}

// TestNewConnection covers the local source:
//   - browsing, searching and fetching covers from the index through one catalog.
//   - being listed under the local key, in search.
//   - offering the orders the catalog lists albums in.
//   - opening the files and reading their lyrics.
func TestNewConnection(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	src := NewConnection(db)

	assert.Equal(t, source.LocalKey, src.Key)
	assert.Equal(t, "Local", src.Name)
	assert.Equal(t, source.LocalKey, src.Kind)
	assert.Equal(t, source.StatusConnected, src.Status)
	assert.True(t, src.InSearch)
	require.NoError(t, src.Err)
	assert.IsType(t, &Catalog{}, src.Browser)
	assert.Same(t, src.Browser, src.Searcher, "one catalog browses and searches")
	assert.Same(t, src.Browser, src.Art, "the catalog fetches the covers")
	assert.Equal(t, store.AlbumOrders(), src.Sorts)
	assert.Empty(t, src.Host, "the local files have no host")
	assert.IsType(t, &local.Source{}, src.Open, "the files open from their paths")
	require.NotNil(t, src.Lyrics, "the files keep lyrics")

	_, err = src.Lyrics(t.Context(), &catalog.Track{Source: source.LocalKey, Ref: "relative.flac"})
	require.Error(t, err, "the lyrics come from the file the Ref names")

	page, err := src.Browser.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err, "the catalog reads the store it was given")
	assert.Empty(t, page.Items)
}
