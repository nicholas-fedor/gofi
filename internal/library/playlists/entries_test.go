// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// songs returns a song's item for each title, in order.
//
// Parameters:
//   - names: the titles.
//
// Returns:
//   - []playback.Item: the items.
func songs(names ...string) []playback.Item {
	items := make([]playback.Item, 0, len(names))
	for _, name := range names {
		items = append(items, song(name))
	}

	return items
}

// withPlaylist returns a library with one playlist, Mix, holding songs titled by names.
//
// Parameters:
//   - t: the test.
//   - names: the songs' titles, in order.
//
// Returns:
//   - *Library: the library.
func withPlaylist(t *testing.T, names ...string) *Library {
	t.Helper()

	lib := testLibrary(t)

	_, err := lib.Create(t.Context(), "Mix")
	require.NoError(t, err)

	if len(names) > 0 {
		_, err = lib.Add(t.Context(), "Mix", songs(names...))
		require.NoError(t, err)
	}

	return lib
}

// TestAdd covers adding to the end:
//   - items go after the entries in their order.
//   - the playlist's count, length and update time follow.
//   - radio stations and other address refs are left out and counted.
//   - an add of nothing, of only stations, or to no playlist is refused.
func TestAdd(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t, "A")
	later := testNow.Add(time.Hour)
	lib.now = func() time.Time { return later }

	linked := song("Linked")
	linked.Source, linked.Ref = "youtube:4", "https://www.youtube.com/watch?v=abc"

	added, err := lib.Add(ctx, "mix", []playback.Item{song("B"), station(), linked, song("C")})
	require.NoError(t, err)
	assert.Equal(t, 2, added.Added)
	assert.Equal(t, 2, added.Skipped)
	assert.Equal(t, 3, added.Playlist.Count)
	assert.Equal(t, 3*song("A").Duration, added.Playlist.Duration)
	assert.Equal(t, later.Unix(), added.Playlist.Updated.Unix(), "a change marks the playlist updated")
	assert.Equal(t, testNow.Unix(), added.Playlist.Created.Unix())
	assert.Equal(t, []string{"A", "B", "C"}, titles(t, lib, "Mix"))

	_, err = lib.Add(ctx, "Mix", nil)
	require.ErrorIs(t, err, ErrNothingToAdd)

	_, err = lib.Add(ctx, "Mix", []playback.Item{station()})
	require.ErrorIs(t, err, ErrNotKept)

	_, err = lib.Add(ctx, "Nothing", songs("D"))
	require.ErrorIs(t, err, ErrNoPlaylist)

	assert.Equal(t, []string{"A", "B", "C"}, titles(t, lib, "Mix"))
}

// TestAddFull covers the most entries a playlist holds: an add past it is refused whole.
func TestAddFull(t *testing.T) {
	t.Parallel()

	lib := withPlaylist(t, "A", "B")
	lib.most = 3

	_, err := lib.Add(t.Context(), "Mix", songs("C", "D"))
	require.ErrorIs(t, err, ErrFull)

	_, err = lib.Add(t.Context(), "Mix", songs("C"))
	require.NoError(t, err)
	assert.Equal(t, []string{"A", "B", "C"}, titles(t, lib, "Mix"))
}

// TestInsert covers adding at a position:
//   - at the front, in the middle and at the end, the entries after it move down and the positions
//     stay dense.
//   - a position past the end or before the start is refused.
func TestInsert(t *testing.T) {
	t.Parallel()

	// tests lists each insert and the titles after it.
	tests := []struct {
		// name names the case.
		name string
		// want are the titles after the insert.
		want []string
		// at is where the items go.
		at int
	}{
		{name: "front", at: 0, want: []string{"X", "Y", "A", "B", "C"}},
		{name: "middle", at: 1, want: []string{"A", "X", "Y", "B", "C"}},
		{name: "end", at: 3, want: []string{"A", "B", "C", "X", "Y"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lib := withPlaylist(t, "A", "B", "C")

			added, err := lib.Insert(t.Context(), "Mix", tt.at, songs("X", "Y"))
			require.NoError(t, err)
			assert.Equal(t, 5, added.Playlist.Count)
			assert.Equal(t, tt.want, titles(t, lib, "Mix"))
		})
	}

	lib := withPlaylist(t, "A")

	_, err := lib.Insert(t.Context(), "Mix", 2, songs("X"))
	require.ErrorIs(t, err, ErrNoEntry)

	_, err = lib.Insert(t.Context(), "Mix", -1, songs("X"))
	require.ErrorIs(t, err, ErrNoEntry)
}

// TestRemove covers removing by position:
//   - the entries after each move up.
//   - a position named twice removes one entry.
//   - a position outside the playlist removes nothing.
func TestRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t, "A", "B", "C", "D", "E")

	removed, err := lib.Remove(ctx, "Mix", []int{3, 1, 3})
	require.NoError(t, err)
	assert.Equal(t, 3, removed.Count)
	assert.Equal(t, []string{"A", "C", "E"}, titles(t, lib, "Mix"))

	_, err = lib.Remove(ctx, "Mix", []int{0, 3})
	require.ErrorIs(t, err, ErrNoEntry)

	_, err = lib.Remove(ctx, "Mix", []int{-1})
	require.ErrorIs(t, err, ErrNoEntry)

	_, err = lib.Remove(ctx, "Mix", nil)
	require.ErrorIs(t, err, ErrNoEntry)

	assert.Equal(t, []string{"A", "C", "E"}, titles(t, lib, "Mix"), "a refused remove removes nothing")

	removed, err = lib.Remove(ctx, "Mix", []int{0, 1, 2})
	require.NoError(t, err)
	assert.Zero(t, removed.Count)
}

// TestMove covers moving an entry first to last, last to first, within the middle and onto itself.
// The positions are dense after each. A position outside the playlist is refused.
func TestMove(t *testing.T) {
	t.Parallel()

	// tests lists each move and the titles after it.
	tests := []struct {
		// name names the case.
		name string
		// want are the titles after the move.
		want []string
		// from is the entry's position.
		from int
		// to is its new position.
		to int
	}{
		{name: "first to last", from: 0, to: 3, want: []string{"B", "C", "D", "A"}},
		{name: "last to first", from: 3, to: 0, want: []string{"D", "A", "B", "C"}},
		{name: "down in the middle", from: 1, to: 2, want: []string{"A", "C", "B", "D"}},
		{name: "up in the middle", from: 2, to: 1, want: []string{"A", "C", "B", "D"}},
		{name: "onto itself", from: 2, to: 2, want: []string{"A", "B", "C", "D"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lib := withPlaylist(t, "A", "B", "C", "D")

			moved, err := lib.Move(t.Context(), "Mix", tt.from, tt.to)
			require.NoError(t, err)
			assert.Equal(t, 4, moved.Count)
			assert.Equal(t, tt.want, titles(t, lib, "Mix"))
		})
	}

	lib := withPlaylist(t, "A", "B")

	_, err := lib.Move(t.Context(), "Mix", 0, 2)
	require.ErrorIs(t, err, ErrNoEntry)

	_, err = lib.Move(t.Context(), "Mix", -1, 0)
	require.ErrorIs(t, err, ErrNoEntry)

	_, err = lib.Move(t.Context(), "Other", 0, 1)
	require.ErrorIs(t, err, ErrNoPlaylist)
}

// TestChangesAreTransactions covers an add that fails partway, as a trigger refuses the second
// item. The playlist is left as it was: its entries where they were, nothing added and its update
// time unchanged.
func TestChangesAreTransactions(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := withPlaylist(t, "A", "B")
	lib.now = func() time.Time { return testNow.Add(time.Hour) }

	exec(t, lib.db, `CREATE TRIGGER refuse BEFORE INSERT ON playlist_entries WHEN new.title = 'Boom'
		BEGIN SELECT RAISE(ABORT, 'refused'); END`)

	_, err := lib.Insert(ctx, "Mix", 0, songs("X", "Boom"))
	require.Error(t, err)

	assert.Equal(t, []string{"A", "B"}, titles(t, lib, "Mix"))

	found, err := lib.Find(ctx, "Mix")
	require.NoError(t, err)
	assert.Equal(t, testNow.Unix(), found.Updated.Unix())
}

// TestOutside covers the failure of a position outside a playlist, which names the first
// position outside it from 1, as the CLI counts.
func TestOutside(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, outside(-1, 4, 3), ErrNoEntry)
	require.EqualError(t, outside(-1, 4, 3), "no entry at that position: 0 of 3")
	require.EqualError(t, outside(0, 4, 3), "no entry at that position: 5 of 3")
}

// TestKeeps covers which items a playlist keeps: what a source plays by an opaque ref, and not
// radio stations, address refs, or items of no source or of the playlists themselves.
func TestKeeps(t *testing.T) {
	t.Parallel()

	local := song("Local")
	local.Source, local.Ref = "local", "/music/a.flac"

	episode := song("Episode")
	episode.Source, episode.Ref = "podcast", "42"

	nested := song("Nested")
	nested.Source = source.PlaylistsKey

	empty := song("Empty")
	empty.Ref = ""

	addressed := song("Addressed")
	addressed.Ref = "http://cdn.example/a.mp3"

	for _, item := range []playback.Item{local, episode, song("Remote")} {
		assert.True(t, keeps(&item), item.Title)
	}

	for _, item := range []playback.Item{station(), nested, empty, addressed} {
		assert.False(t, keeps(&item), item.Title)
	}
}
