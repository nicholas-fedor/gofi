// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestList covers listing the playlists in the default order, the most recently created first,
// each with its count and the length of its entries whose length is known.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	for i, name := range []string{"beta", "Alpha", "Gamma"} {
		lib.now = func() time.Time { return testNow.Add(time.Duration(i) * time.Hour) }

		_, err := lib.Create(ctx, name)
		require.NoError(t, err)
	}

	unknown := song("Unknown")
	unknown.Duration = 0

	_, err := lib.Add(ctx, "beta", append(songs("A", "B"), unknown))
	require.NoError(t, err)

	all, err := lib.List(ctx, DefaultSort)
	require.NoError(t, err)
	require.Len(t, all, 3)
	assert.Equal(t, []string{"Gamma", "Alpha", "beta"}, []string{all[0].Name, all[1].Name, all[2].Name})
	assert.Zero(t, all[1].Count)
	assert.Equal(t, 3, all[2].Count)
	assert.Equal(t, 2*song("A").Duration, all[2].Duration)
}

// TestListOrders covers listing the playlists in each order gofi offers:
//   - the most recently created first, the newest of those created in one second first.
//   - by name without case.
//   - the most recently changed first.
//   - the most entries first, and by name among those with as many.
//
// An order gofi does not offer is refused before any query.
func TestListOrders(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	// Late Night and Bristol Sound are created in the same second, Bristol Sound after it.
	created := []struct {
		// name is the playlist's name.
		name string
		// hour is when it is created, in hours after testNow.
		hour int
	}{
		{name: "Road Trip", hour: 0},
		{name: "sunday", hour: 1},
		{name: "Late Night", hour: 2},
		{name: "Bristol Sound", hour: 2},
	}

	for _, playlist := range created {
		lib.now = func() time.Time { return testNow.Add(time.Duration(playlist.hour) * time.Hour) }

		_, err := lib.Create(ctx, playlist.name)
		require.NoError(t, err)
	}

	lib.now = func() time.Time { return testNow.Add(5 * time.Hour) }

	_, err := lib.Add(ctx, "Road Trip", songs("A", "B"))
	require.NoError(t, err)

	lib.now = func() time.Time { return testNow.Add(4 * time.Hour) }

	_, err = lib.Add(ctx, "sunday", songs("C", "D"))
	require.NoError(t, err)

	// tests lists each order with the names it lists.
	tests := []struct {
		// name names the case.
		name string
		// want are the playlists' names in order.
		want []string
		// order is the order.
		order catalog.PlaylistSort
	}{
		{
			name: "added", order: catalog.PlaylistAdded,
			want: []string{"Bristol Sound", "Late Night", "sunday", "Road Trip"},
		},
		{
			name: "name", order: catalog.PlaylistName,
			want: []string{"Bristol Sound", "Late Night", "Road Trip", "sunday"},
		},
		{
			name: "changed", order: catalog.PlaylistChanged,
			want: []string{"Road Trip", "sunday", "Bristol Sound", "Late Night"},
		},
		{
			name: "tracks", order: catalog.PlaylistTracks,
			want: []string{"Road Trip", "sunday", "Bristol Sound", "Late Night"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			all, listErr := lib.List(ctx, tt.order)
			require.NoError(t, listErr)

			names := make([]string, 0, len(all))
			for i := range all {
				names = append(names, all[i].Name)
			}

			assert.Equal(t, tt.want, names)
		})
	}

	for _, order := range []catalog.PlaylistSort{catalog.PlaylistSourceOrder, 0} {
		_, err = lib.List(ctx, order)
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort, order.String())
	}
}

// TestListOverlong covers a playlist whose entries add up past the longest Duration, about 292
// years, as two entries a server gave such lengths do. Its length is the longest Duration rather
// than one that wraps.
func TestListOverlong(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	_, err := lib.Create(ctx, "endless")
	require.NoError(t, err)

	long := songs("A", "B")
	for i := range long {
		long[i].Duration = math.MaxInt64
	}

	_, err = lib.Add(ctx, "endless", long)
	require.NoError(t, err)

	all, err := lib.List(ctx, DefaultSort)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, time.Duration(math.MaxInt64), all[0].Duration)
}

// TestFind covers finding a playlist by its name in any case, with its words joined, and by its ID.
// It also covers the refusal of a name or ID nothing has.
func TestFind(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	created, err := lib.Create(ctx, "Road Trip")
	require.NoError(t, err)

	found, err := lib.Find(ctx, " ROAD  trip ")
	require.NoError(t, err)
	assert.Equal(t, created, found)

	byID, err := lib.playlist(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created, byID)

	_, err = lib.Find(ctx, "Road")
	require.ErrorIs(t, err, ErrNoPlaylist)

	_, err = lib.playlist(ctx, created.ID+1)
	require.ErrorIs(t, err, ErrNoPlaylist)
}

// TestCheck covers the library telling which of a set of items can still play, as its checker tells
// it of its entries. It also covers passing on the checker's failure.
func TestCheck(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	lib.UseChecker(gone{titles: map[string]bool{"B": true}, err: nil, short: false})

	found, err := lib.Check(ctx, songs("A", "B"))
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{availability.Available, availability.SourceGone}, found)

	lib.UseChecker(gone{titles: nil, err: errCheck, short: false})

	_, err = lib.Check(ctx, songs("A"))
	require.ErrorIs(t, err, errCheck)
}

// TestReadsFail covers the reads of a closed database, which fail.
func TestReadsFail(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	require.NoError(t, lib.db.Close())

	_, err := lib.List(ctx, DefaultSort)
	require.Error(t, err)

	_, err = lib.Find(ctx, "A")
	require.Error(t, err)

	_, err = lib.playlist(ctx, 1)
	require.Error(t, err)

	_, err = lib.Create(ctx, "A")
	require.Error(t, err)
}

// TestOnChange covers telling of the changes to gofi's own playlists. Every change that goes
// through tells of itself once, and one that fails tells nothing.
func TestOnChange(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	sent := 0
	k := testLibrary(t, queuetest.Empty)
	k.OnChange(func() { sent++ })

	_, err := k.Create(ctx, "Focus")
	require.NoError(t, err)
	_, err = k.Add(ctx, "Focus", []queue.Item{song("Angel"), song("Teardrop")})
	require.NoError(t, err)
	_, err = k.Move(ctx, "Focus", 0, 1)
	require.NoError(t, err)
	_, err = k.Remove(ctx, "Focus", []int{0})
	require.NoError(t, err)
	renamed, err := k.Rename(ctx, "Focus", "Deep Focus")
	require.NoError(t, err)
	_, err = k.Delete(ctx, renamed.ID, renamed.Count)
	require.NoError(t, err)
	assert.Equal(t, 6, sent)

	_, err = k.Delete(ctx, renamed.ID, renamed.Count)
	require.ErrorIs(t, err, ErrNoPlaylist)
	assert.Equal(t, 6, sent, "a refused change tells nothing")
}

// TestClean covers joining a name's words by single spaces, as the CLI joins them.
func TestClean(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Road Trip", Clean("  Road \t Trip\n"))
	assert.Empty(t, Clean(" \t "))
}

// TestCheckName covers the names a playlist may take and the ones refused: empty, overlong, or
// with control characters.
func TestCheckName(t *testing.T) {
	t.Parallel()

	// tests lists each name and whether it is refused.
	tests := []struct {
		// name is the cleaned name.
		name string
		// bad reports whether it is refused.
		bad bool
	}{
		{name: "Road Trip", bad: false},
		{name: "Mötley Crüe 🎸", bad: false},
		{name: strings.Repeat("é", maxName), bad: false},
		{name: strings.Repeat("é", maxName+1), bad: true},
		{name: "", bad: true},
		{name: "bell\a", bad: true},
		{name: "bad \xff", bad: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := checkName(tt.name)
			if tt.bad {
				require.ErrorIs(t, err, ErrBadName)

				return
			}

			require.NoError(t, err)
		})
	}
}

// TestFoldKey covers the key two names share when they differ only in case, beyond ASCII: the
// same pairs [strings.EqualFold] matches share a key, and different names do not.
func TestFoldKey(t *testing.T) {
	t.Parallel()

	for _, pair := range [][2]string{
		{"Road Trip", "ROAD TRIP"},
		{"Mötley", "MÖTLEY"},
		{"Ωmega", "ωMEGA"},
		{"\u212a", "k"}, // The Kelvin sign.
	} {
		require.True(t, strings.EqualFold(pair[0], pair[1]))
		assert.Equal(t, foldKey(pair[0]), foldKey(pair[1]), "%+v", pair)
	}

	assert.NotEqual(t, foldKey("Mötley"), foldKey("Motley"))
}
