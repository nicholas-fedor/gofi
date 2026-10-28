// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// markedFavorites marks the stations it holds as favorites, or fails every query with err.
type markedFavorites struct {
	// err fails every query when set.
	err error
	// ids are the favorite stations.
	ids map[int64]bool
}

// errFavorites is the failure of a favorites query.
var errFavorites = errors.New("favorites query failed")

// FavoriteStations returns the stations of ids that are among the favorites, or err.
//
// Parameters:
//   - ids: the stations.
//
// Returns:
//   - map[int64]bool: the favorites among them.
//   - error: err.
func (f markedFavorites) FavoriteStations(_ context.Context, ids []int64) (map[int64]bool, error) {
	if f.err != nil {
		return nil, f.err
	}

	found := make(map[int64]bool, len(ids))
	for _, id := range ids {
		found[id] = f.ids[id]
	}

	return found, nil
}

// TestLibraryStations covers listing the stations by name, with the details the user gave and
// the stream reported filled in and the rest blank, none marked without favorites, and a closed
// store failing the listing.
func TestLibraryStations(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	lib := NewLibrary(db, nil)

	none, err := lib.Stations(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = AddDetailed(t.Context(), db, "KEXP 90.3", "https://kexp.example/stream",
		Details{Genre: "Indie / alternative", Country: "us"})
	require.NoError(t, err)

	_, err = Add(t.Context(), db, "FIP", "https://fip.example/stream.mp3")
	require.NoError(t, err)

	require.NoError(t, Fill(t.Context(), db, "https://kexp.example/stream", media.Live{
		Name: "KEXP", Genre: "Eclectic", Description: "Where the music matters",
		Format: media.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 160}, Variable: false, ICY: true,
	}))

	rows, err := lib.Stations(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, 2)

	for i := range rows {
		assert.Positive(t, rows[i].ID, "a station keeps its ID")
		assert.False(t, rows[i].Added.IsZero(), "a station keeps when it was added")
		assert.False(t, rows[i].Favorite)

		rows[i].ID, rows[i].Added = 0, time.Time{}
	}

	assert.Equal(t, "FIP", rows[0].Name)
	assert.Empty(t, rows[0].Codec)
	assert.Equal(t, "KEXP 90.3", rows[1].Name)
	assert.Equal(t, "Indie / alternative", rows[1].Genre, "the user's genre stays over the stream's")
	assert.Equal(t, "AAC", rows[1].Codec)
	assert.Equal(t, "US", rows[1].Country)
	assert.Equal(t, 160, rows[1].Kbps)

	require.NoError(t, db.Close())

	_, err = lib.Stations(t.Context())
	require.Error(t, err, "a closed store fails the listing")
}

// TestLibraryFavorites covers the favorite stations, which the listing marks and lists first,
// each group by name, and a favorites query that fails, which fails the listing.
func TestLibraryFavorites(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	names := []string{"dublab", "FIP", "NTS Radio 1"}
	added := make([]Station, 0, len(names))

	for _, name := range names {
		station, err := Add(t.Context(), db, name, "https://"+strings.ReplaceAll(name, " ", "")+".example/s")
		require.NoError(t, err)

		added = append(added, station)
	}

	favs := markedFavorites{err: nil, ids: map[int64]bool{added[2].ID: true, added[1].ID: true}}

	rows, err := NewLibrary(db, favs).Stations(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"FIP", "NTS Radio 1", "dublab"}, []string{rows[0].Name, rows[1].Name, rows[2].Name})
	assert.Equal(t, []bool{true, true, false}, []bool{rows[0].Favorite, rows[1].Favorite, rows[2].Favorite})

	_, err = NewLibrary(db, markedFavorites{err: errFavorites, ids: nil}).Stations(t.Context())
	require.ErrorIs(t, err, errFavorites, "a favorites query that fails fails the listing")
}

// TestLibraryEdits covers changing a station, removing it, and the refusals the stations make.
func TestLibraryEdits(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	lib := NewLibrary(db, nil)
	ctx := t.Context()

	_, err := lib.AddStation(ctx, "NTS 1", "https://stream-relay-geo.ntslive.net/stream", Details{})
	require.NoError(t, err)
	require.NoError(t, lib.UpdateStation(ctx, "NTS 1", Change{
		Name: "NTS Radio 1", URL: "https://stream-relay-geo.ntslive.net/stream", Genre: "Eclectic", Country: "gb",
	}))

	changed, err := Find(ctx, db, "NTS Radio 1")
	require.NoError(t, err)
	assert.Equal(t, "GB", changed.Country)

	require.ErrorIs(t, lib.UpdateStation(ctx, "NTS 1", Change{Name: "x", URL: "https://x.example"}), ErrNoStation)
	require.NoError(t, lib.RemoveStation(ctx, "NTS Radio 1"))
	require.ErrorIs(t, lib.RemoveStation(ctx, "NTS Radio 1"), ErrNoStation)
}

// TestLibraryImport covers reading a playlist named under ~, as the Import dialog takes it,
// adding its stations with the ones whose names a station has left out, a missing file, and a
// read after its context ended.
func TestLibraryImport(t *testing.T) {
	t.Parallel()

	lib := NewLibrary(openStore(t), nil)
	ctx := t.Context()

	// The playlist sits in the test home, so a ~ path names it. Each test gets its own.
	name := "stations-" + t.Name() + ".m3u"
	path := filepath.Join(xdg.Home, name)
	playlist := "#EXTM3U\n#EXTINF:-1,FIP\nhttps://icecast.radiofrance.fr/fip-hifi.aac\n" +
		"#EXTINF:-1,KEXP 90.3\nhttps://kexp.streamguys1.com/kexp160.aac\n"

	require.NoError(t, os.WriteFile(path, []byte(playlist), 0o600))
	t.Cleanup(func() { _ = os.Remove(path) })

	found, err := lib.ReadPlaylist(ctx, " ~/"+name+" ")
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, Entry{Name: "FIP", URL: "https://icecast.radiofrance.fr/fip-hifi.aac"}, found[0])

	_, err = lib.AddStation(ctx, "FIP", "https://fip.example/other", Details{})
	require.NoError(t, err)

	tally, err := lib.ImportStations(ctx, found)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 1, Skipped: 1}, tally)

	_, err = lib.ReadPlaylist(ctx, "~/missing-"+name)
	require.ErrorIs(t, err, fs.ErrNotExist)

	_, err = lib.ReadPlaylist(ctx, "")
	require.Error(t, err)

	done, cancel := context.WithCancel(ctx)
	cancel()

	_, err = lib.ReadPlaylist(done, "~/"+name)
	require.ErrorIs(t, err, context.Canceled)
}

// TestLibraryFindAndKeep covers finding a kept station by its ID, and keeping a station found
// elsewhere, which the library adds once and finds after.
func TestLibraryFindAndKeep(t *testing.T) {
	t.Parallel()

	lib := NewLibrary(openStore(t), nil)
	ctx := t.Context()
	entry := Entry{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"}

	kept, err := lib.Keep(ctx, &entry, Details{})
	require.NoError(t, err)
	assert.Equal(t, entry.URL, kept.URL)

	again, err := lib.Keep(ctx, &entry, Details{})
	require.NoError(t, err)
	assert.Equal(t, kept, again, "a kept station is found, not added again")

	found, err := lib.Find(ctx, strconv.FormatInt(kept.ID, 10))
	require.NoError(t, err)
	assert.Equal(t, kept, found)
}

// TestLibraryChanges covers adding a station with its details, importing a playlist with a
// name taken left out, changing a station and removing one, each telling of the change, while an
// import that adds nothing and a refusal tell nothing.
func TestLibraryChanges(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()
	told := 0
	lib := NewLibrary(db, nil)
	lib.OnChange(func() { told++ })

	station, err := lib.AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3",
		Details{Genre: "Ambient", Country: "us"})
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", station.Name)
	assert.Equal(t, "US", station.Country)

	_, err = lib.AddStation(ctx, "Groove Salad", "https://ice.somafm.com/x", Details{})
	require.ErrorIs(t, err, ErrExists)

	entries := []Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	}

	tally, err := lib.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 1, Skipped: 1}, tally)

	tally, err = lib.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 0, Skipped: 2}, tally)

	require.NoError(t, lib.UpdateStation(ctx, "Drone Zone", Change{
		Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-256-mp3", Genre: "Ambient", Country: "",
	}))
	require.NoError(t, lib.RemoveStation(ctx, "Drone Zone"))
	require.ErrorIs(t, lib.RemoveStation(ctx, "Drone Zone"), ErrNoStation)

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, 4, told)
}

// TestLibraryStation covers a station becoming a radio item played from its stream URL, with the
// codec and bitrate its stream reported, as the Radio view plays it, and a station that does not
// exist.
func TestLibraryStation(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	lib := NewLibrary(db, nil)

	const groove = "https://ice.somafm.com/groovesalad-128-mp3"

	_, err := Add(t.Context(), db, "Groove Salad", groove)
	require.NoError(t, err)

	item, err := lib.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, source.RadioKey, item.Source)
	assert.Equal(t, groove, item.Ref)
	assert.Equal(t, "Groove Salad", item.Title)
	assert.Equal(t, media.Format{}, item.Format, "nothing is known of the stream before it plays")

	require.NoError(t, Fill(t.Context(), db, groove, media.Live{
		Name: "", Genre: "", Description: "",
		Format: media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128}, Variable: false, ICY: true,
	}))

	item, err = lib.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, Item("Groove Salad", groove, "MP3", 128), item)

	_, err = lib.Station(t.Context(), "nope")
	require.ErrorIs(t, err, ErrNoStation)
}
