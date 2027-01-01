// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestSyncServer covers syncing the favorites of a server's items:
//   - the first sync marks on the server the favorites gofi kept of its items, each marked when the
//     server says, and keeps them with the server's own.
//   - a later sync follows the server, dropping what it no longer keeps and marking nothing there.
//   - a favorite of another source stays.
//   - a server that does not answer changes nothing.
func TestSyncServer(t *testing.T) {
	t.Parallel()

	lib := testLibrary(t, nil)
	heard := 0
	lib.OnChange(func() { heard++ })

	added(t, lib, serverSong("s9", "Exchange"), KindTrack)
	added(t, lib, song("Angel"), KindTrack)

	starredAt := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	server := newFakeStars(source.Starred{
		Tracks: []source.Marked[catalog.Track]{{At: starredAt, Item: serverSong("s1", "Teardrop").Track}},
		Albums: []source.Marked[catalog.Album]{{At: time.Time{}, Item: catalog.Album{
			Source: starServer, Ref: "al1", Title: "Mezzanine", Artist: "Massive Attack",
		}}},
		Artists: nil,
	})

	heard = 0
	require.NoError(t, lib.SyncServer(t.Context(), starServer, server))
	assert.Equal(t, []string{"star tracks s9"}, server.sent(), "gofi's own favorite reaches the server")
	assert.True(t, isFavorite(t, lib, KindTrack, "s9"))
	assert.True(t, isFavorite(t, lib, KindTrack, "s1"))
	assert.True(t, isFavorite(t, lib, KindAlbum, "al1"))
	assert.Equal(t, 1, heard)

	list, err := lib.List(t.Context(), KindTrack, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	teardrop := slices.IndexFunc(list.Items, func(f Favorite) bool { return f.Ref == "s1" })
	require.GreaterOrEqual(t, teardrop, 0)
	assert.True(t, starredAt.Equal(list.Items[teardrop].Added), "marked when the server says")

	exchange := slices.IndexFunc(list.Items, func(f Favorite) bool { return f.Ref == "s9" })
	require.GreaterOrEqual(t, exchange, 0)
	assert.Equal(t, "Exchange", list.Items[exchange].Title, "gofi's favorite keeps its snapshot")

	server.set(func() { server.starred.Tracks = nil })
	require.NoError(t, lib.SyncServer(t.Context(), starServer, server))
	assert.Empty(t, server.sent(), "the server keeps its favorites now")
	assert.False(t, isFavorite(t, lib, KindTrack, "s9"))
	assert.False(t, isFavorite(t, lib, KindTrack, "s1"))
	assert.True(t, isFavorite(t, lib, KindAlbum, "al1"))

	angel := song("Angel")
	found, err := lib.Is(t.Context(), []Key{TrackKey(angel.Source, angel.Ref)})
	require.NoError(t, err)
	assert.Len(t, found, 1, "another source's favorite stays")

	server.set(func() { server.down = true })
	require.ErrorIs(t, lib.SyncServer(t.Context(), starServer, server), errStarsDown)
	assert.True(t, isFavorite(t, lib, KindAlbum, "al1"), "a failed sync changes nothing")
}

// TestSyncServerRefusal covers a first sync whose marks the server refuses as one call. gofi then
// marks them one at a time, keeps the ones the server took, and drops the one it refused. A server
// that does not answer then changes nothing.
func TestSyncServerRefusal(t *testing.T) {
	t.Parallel()

	lib := testLibrary(t, nil)
	added(t, lib, serverSong("s1", "Teardrop"), KindTrack)
	added(t, lib, serverSong("gone", "Lost"), KindTrack)

	server := newFakeStars(source.Starred{})
	server.set(func() { server.unknown["gone"] = true })

	require.NoError(t, lib.SyncServer(t.Context(), starServer, server))
	assert.Len(t, server.sent(), 3, "one call, then one for each favorite")
	assert.True(t, isFavorite(t, lib, KindTrack, "s1"))
	assert.False(t, isFavorite(t, lib, KindTrack, "gone"), "the server cannot keep a ref it does not know")

	other := testLibrary(t, nil)
	added(t, other, serverSong("s1", "Teardrop"), KindTrack)

	down := newFakeStars(source.Starred{})
	down.set(func() {
		down.unknown["s1"] = true
		down.downOnRefusal = true
	})

	require.ErrorIs(t, other.SyncServer(t.Context(), starServer, down), errStarsDown)
	assert.True(t, isFavorite(t, other, KindTrack, "s1"), "a server that stops answering changes nothing")
}

// TestSyncServerSince covers the first sync of a source that was edited to another library. The server is
// sent only the favorite added since the edit, and the one from before it goes.
func TestSyncServerSince(t *testing.T) {
	t.Parallel()

	lib := testLibrary(t, nil)
	added(t, lib, serverSong("s1", "Teardrop"), KindTrack)
	added(t, lib, serverSong("s2", "Angel"), KindTrack)

	server := newFakeStars(source.Starred{})

	// The library's clock gives the second favorite this time.
	edited := testNow.Add(2 * time.Second)

	lib.UseSince(func(string) time.Time { return edited })
	require.NoError(t, lib.SyncServer(t.Context(), starServer, server))

	assert.Equal(t, []string{"star tracks s2"}, server.sent())
	assert.False(t, isFavorite(t, lib, KindTrack, "s1"), "a favorite of the library before the edit goes")
	assert.True(t, isFavorite(t, lib, KindTrack, "s2"))
}
