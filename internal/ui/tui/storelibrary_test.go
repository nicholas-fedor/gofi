// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// fixtureMusic is the library package's tagged fixture folder.
const fixtureMusic = "../../library/testdata/music"

// TestStoreLibrary covers the store-backed resolver turning paths into queue items, with
// indexed tags and the ref of the album the catalog files them under or, for files the index
// lacks, the file name and no album, and a closed store failing the lookup.
func TestStoreLibrary(t *testing.T) {
	t.Parallel()

	music := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(music, os.DirFS(fixtureMusic)))

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	_, err = library.NewScanner(db).Scan(t.Context(), []string{music})
	require.NoError(t, err)

	lib := storeLibrary{db: db}

	indexed := filepath.Join(music, "Massive Attack", "Mezzanine", "03 Teardrop.mp3")
	unindexed := filepath.Join(music, "elsewhere.flac")

	track, err := library.TrackAt(t.Context(), db, indexed)
	require.NoError(t, err)

	items, err := lib.Items(t.Context(), []string{indexed, unindexed})
	require.NoError(t, err)
	assert.Equal(t, trackItem(&track), items[0], "an indexed file keeps its tags")
	assert.Equal(t, "Teardrop", items[0].Title)
	assert.Equal(t, track.Format(), items[0].Format, "an indexed file keeps its stream format")
	assert.NotZero(t, items[0].Format.SampleRate, "the scan read the stream header")
	assert.Equal(t, "Massive Attack\x1fMezzanine", items[0].AlbumRef, "an indexed file names its album")
	assert.Empty(t, items[1].AlbumRef, "a file outside the index has no album")
	assert.Equal(t, local.Item(unindexed), items[1], "a file outside the index is named after itself")

	require.NoError(t, db.Close())

	_, err = lib.Items(t.Context(), []string{unindexed})
	require.Error(t, err, "a closed store fails the lookup")
}

// TestStoreLibraryStation covers a station becoming a radio item played from its stream URL,
// with the codec and bitrate its stream reported, as the Radio view plays it, and a station that
// does not exist.
func TestStoreLibraryStation(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	const groove = "https://ice.somafm.com/groovesalad-128-mp3"

	_, err = stations.Add(t.Context(), db, "Groove Salad", groove)
	require.NoError(t, err)

	lib := storeLibrary{db: db}

	item, err := lib.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, sources.RadioKey, item.Source)
	assert.Equal(t, groove, item.Ref)
	assert.Equal(t, "Groove Salad", item.Title)
	assert.Equal(t, playback.Format{}, item.Format, "nothing is known of the stream before it plays")

	require.NoError(t, stations.Fill(t.Context(), db, groove, playback.Stream{
		Name: "", Genre: "", Description: "",
		Format: playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128}, Variable: false, ICY: true,
	}))

	item, err = lib.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, radioItem(&radioStation{
		name: "Groove Salad", url: groove, genre: "", codec: "MP3", country: "", kbps: 128, decoder: 0, variable: false,
	}), item)

	_, err = lib.Station(t.Context(), "nope")
	require.ErrorIs(t, err, stations.ErrNoStation)
}
