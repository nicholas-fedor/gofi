// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestRecordList covers keeping plays and listing them newest first, a page at a time:
//   - the count as the total.
//   - the snapshot each keeps.
//   - an offset past the end.
func TestRecordList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	for i, title := range []string{"Angel", "Teardrop", "Inertia Creeps"} {
		record(t, plays, entry(uint64(i+1), title, 6*time.Minute).Item, i)
	}

	all, err := plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	assert.Equal(t, []string{"Inertia Creeps", "Teardrop", "Angel"}, titles(all))

	newest := all.Items[0]
	assert.Equal(t, []any{
		"local", "/music/Inertia Creeps.flac", "Massive Attack", "Massive Attack", "Mezzanine", 6 * time.Minute,
	}, []any{newest.Source, newest.Ref, newest.Artist, newest.ArtistRef, newest.Album, newest.Duration})
	assert.Equal(t, testStart.Add(2*time.Minute).Unix(), newest.Started.Unix())
	assert.Equal(t, 30*time.Second, newest.Heard)

	page, err := plays.List(ctx, catalog.ListQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []string{"Teardrop"}, titles(page))

	past, err := plays.List(ctx, catalog.ListQuery{Offset: 9, Limit: 1})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 3, past.Total)
}

// TestLength covers adding up how long the plays are. That is nothing with no plays, and the plays'
// lengths together once some are kept.
func TestLength(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	length, err := plays.Length(ctx)
	require.NoError(t, err)
	assert.Zero(t, length)

	record(t, plays, entry(1, "Angel", 6*time.Minute).Item, 0)
	record(t, plays, entry(2, "Teardrop", 5*time.Minute).Item, 1)

	length, err = plays.Length(ctx)
	require.NoError(t, err)
	assert.Equal(t, 11*time.Minute, length)
}

// TestPlayCount covers reading one item's play count.
//
// It counts the item's plays and keeps the start of the newest as its last. The same ref in another
// source is another item. A station the user added counts by its ID.
//
// A station the user did not add and a track whose ref is an address keep no ref, so they count for
// no item. An item never played has the zero count.
func TestPlayCount(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	plays := NewLog(db)

	salad, err := stations.NewLibrary(db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	angel, teardrop := entry(1, "Angel", 0).Item, entry(2, "Teardrop", 0).Item
	record(t, plays, angel, 0)
	record(t, plays, teardrop, 2)
	record(t, plays, angel, 5)
	record(t, plays, queue.Item{Source: "radio", Ref: "https://ice.somafm.com/groovesalad", Title: "Groove Salad"}, 6)
	record(t, plays, queue.Item{Source: "radio", Ref: "https://radio.example/live", Title: "Live"}, 7)
	record(t, plays, queue.Item{Source: "youtube:2", Ref: "https://youtu.be/x", Title: "Video"}, 8)

	// tests lists the items asked for and the count each has.
	tests := []struct {
		// want is the item's count.
		want catalog.PlayCount
		// name names the case.
		name string
		// key is the item.
		key Key
	}{
		{
			name: "played twice", key: Key{Source: "local", Ref: angel.Ref},
			want: catalog.PlayCount{Last: testStart.Add(5 * time.Minute), Count: 2},
		},
		{
			name: "played once", key: Key{Source: "local", Ref: teardrop.Ref},
			want: catalog.PlayCount{Last: testStart.Add(2 * time.Minute), Count: 1},
		},
		{name: "same ref in another source", key: Key{Source: "subsonic:3", Ref: angel.Ref}},
		{
			name: "station by its ID", key: Key{Source: "radio", Ref: strconv.FormatInt(salad.ID, 10)},
			want: catalog.PlayCount{Last: testStart.Add(6 * time.Minute), Count: 1},
		},
		{name: "station not added", key: Key{Source: "radio", Ref: ""}},
		{name: "address", key: Key{Source: "youtube:2", Ref: ""}},
		{name: "never played", key: Key{Source: "local", Ref: "/music/Unfinished Sympathy.flac"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := plays.PlayCount(t.Context(), tt.key)
			require.NoError(t, err)
			assert.Equal(t, tt.want.Count, got.Count)
			assert.True(t, tt.want.Last.Equal(got.Last), "last played %v, want %v", got.Last, tt.want.Last)
		})
	}
}

// TestPlayCountSince covers the count of an item whose source was edited to another library. The plays from
// before the edit count for no item, and the first play after it counts as one. Another source's count
// stays.
func TestPlayCountSince(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	edited := testStart.Add(10 * time.Minute)
	plays.UseSince(func(key string) time.Time {
		if key == "subsonic:3" {
			return edited
		}

		return time.Time{}
	})

	song := queue.Item{Source: "subsonic:3", Ref: "s1", Title: "Angel"}
	local := entry(1, "Teardrop", 0).Item

	record(t, plays, song, 0)
	record(t, plays, song, 1)
	record(t, plays, local, 0)

	got, err := plays.PlayCount(ctx, Key{Source: song.Source, Ref: song.Ref})
	require.NoError(t, err)
	assert.Equal(t, catalog.PlayCount{}, got, "the plays are of the library before")

	record(t, plays, song, 11)
	record(t, plays, song, 12)
	record(t, plays, song, 2)
	record(t, plays, local, 11)

	got, err = plays.PlayCount(ctx, Key{Source: song.Source, Ref: song.Ref})
	require.NoError(t, err)
	assert.Equal(t, 2, got.Count, "a late play of the library before does not count")

	got, err = plays.PlayCount(ctx, Key{Source: local.Source, Ref: local.Ref})
	require.NoError(t, err)
	assert.Equal(t, 2, got.Count)
}

// TestPlayCountOutlivesPlays covers a play count past the plays the history keeps, which counts
// every play since the history was last cleared though the oldest plays go, and which a clear
// empties.
func TestPlayCountOutlivesPlays(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))
	plays.keep = 3
	angel := entry(1, "Angel", 0).Item

	for i := range 5 {
		record(t, plays, angel, i)
	}

	all, err := plays.List(ctx, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total, "the history keeps its newest plays")

	got, err := plays.PlayCount(ctx, Key{Source: angel.Source, Ref: angel.Ref})
	require.NoError(t, err)
	assert.Equal(t, 5, got.Count, "the count keeps every play")
	assert.True(t, testStart.Add(4*time.Minute).Equal(got.Last))

	_, err = plays.Clear(ctx)
	require.NoError(t, err)

	got, err = plays.PlayCount(ctx, Key{Source: angel.Source, Ref: angel.Ref})
	require.NoError(t, err)
	assert.Equal(t, catalog.PlayCount{}, got, "a clear forgets the counts too")
}

// TestAlbumPlays covers a source's album totals, which add up the counts of each album's tracks. A
// track's later play without an album keeps the track under the album it had. A track of no album
// and the albums of another source are left out.
func TestAlbumPlays(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	plays := NewLog(newStore(t))

	// track returns a local track of an album.
	track := func(ref, album string) queue.Item {
		return queue.Item{Source: "local", Ref: ref, Title: ref, AlbumRef: album}
	}

	record(t, plays, track("/m/angel", "mezzanine"), 0)
	record(t, plays, track("/m/angel", ""), 1)
	record(t, plays, track("/m/teardrop", "mezzanine"), 2)
	record(t, plays, track("/m/roads", "dummy"), 3)
	record(t, plays, track("/m/single", ""), 4)
	record(t, plays, queue.Item{Source: "subsonic:3", Ref: "s1", Title: "s1", AlbumRef: "mezzanine"}, 5)

	counts, err := plays.AlbumPlays(ctx, "local")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"mezzanine": 3, "dummy": 1}, counts)

	counts, err = plays.AlbumPlays(ctx, "jellyfin:1")
	require.NoError(t, err)
	assert.Empty(t, counts)
}
