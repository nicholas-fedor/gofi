// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestKeeperChanges covers adding a station with its details, importing a playlist with a
// name taken left out, and removing a station, each telling of the change, while an import that
// adds nothing and a refusal tell nothing.
func TestKeeperChanges(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()
	told := 0
	keeper := NewKeeper(db, func() { told++ })

	station, err := keeper.AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3",
		Details{Genre: "Ambient", Country: "us"})
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", station.Name)
	assert.Equal(t, "US", station.Country)

	_, err = keeper.AddStation(ctx, "Groove Salad", "https://ice.somafm.com/x", Details{})
	require.ErrorIs(t, err, ErrExists)

	entries := []Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	}

	tally, err := keeper.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 1, Skipped: 1}, tally)

	tally, err = keeper.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 0, Skipped: 2}, tally)

	require.NoError(t, keeper.RemoveStation(ctx, "Drone Zone"))
	require.ErrorIs(t, keeper.RemoveStation(ctx, "Drone Zone"), ErrNoStation)

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, 3, told)
}

// TestKeeperStation covers a station becoming a radio item played from its stream URL, with the
// codec and bitrate its stream reported, as the Radio view plays it, and a station that does not
// exist.
func TestKeeperStation(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	keeper := NewKeeper(db, func() {})

	const groove = "https://ice.somafm.com/groovesalad-128-mp3"

	_, err := Add(t.Context(), db, "Groove Salad", groove)
	require.NoError(t, err)

	item, err := keeper.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, sources.RadioKey, item.Source)
	assert.Equal(t, groove, item.Ref)
	assert.Equal(t, "Groove Salad", item.Title)
	assert.Equal(t, media.Format{}, item.Format, "nothing is known of the stream before it plays")

	require.NoError(t, Fill(t.Context(), db, groove, playback.Stream{
		Name: "", Genre: "", Description: "",
		Format: media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128}, Variable: false, ICY: true,
	}))

	item, err = keeper.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, Item("Groove Salad", groove, "MP3", 128), item)

	_, err = keeper.Station(t.Context(), "nope")
	require.ErrorIs(t, err, ErrNoStation)
}
