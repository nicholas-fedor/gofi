// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	librarytest "github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// TestPlaylistSourceSet covers the follower's side of the Playlists view.
//
// Its sources come in the menu's order, with gofi first and YouTube after the servers. The counts
// of playlists are kept apart from the counts of albums. The test also covers the status a playlist
// call reports.
func TestPlaylistSourceSet(t *testing.T) {
	t.Parallel()

	server := &playliststest.PlaylistLister{}
	youtube := &playliststest.PlaylistLister{}
	files := source.Connection{Browser: &librarytest.AlbumsBrowser{}, Key: source.LocalKey, Name: localName}
	set := NewFollower([]source.Connection{
		files,
		{Browser: &librarytest.AlbumsBrowser{}, Lists: youtube, Key: youtubeKey, Name: "YouTube", PlaylistsOnly: true},
		{Browser: &librarytest.AlbumsBrowser{}, Lists: server, Key: "subsonic:1", Name: "Zeta"},
	})

	assert.NotEqual(t, source.PlaylistsKey, set.PlaylistSources()[0].Key, "no gofi without its library")

	set.Own(library.NewLists(playlists.NewLibrary(testStore(t), queuetest.Empty, availability.New(testStore(t), os.Stat)), nil, nil), playlists.Sorts())

	keys := make([]string, 0, len(set.list)+1)
	for _, src := range set.PlaylistSources() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.PlaylistsKey, "subsonic:1", youtubeKey}, keys, "the local files keep no playlists")

	set.Tallied("subsonic:1", CountPlaylists, 11)

	count, counted := set.PlaylistTotal("subsonic:1")
	assert.True(t, counted)
	assert.Equal(t, 11, count)

	_, counted = set.Total("subsonic:1")
	assert.False(t, counted, "a count of playlists is no count of albums")

	set.Report("subsonic:1", errors.New("fake: refused"))
	assert.Equal(t, source.StatusOffline, set.list[2].Status)

	set.Report("subsonic:1", context.Canceled)
	assert.Equal(t, source.StatusOffline, set.list[2].Status, "a canceled call says nothing")

	assert.Equal(t, []catalog.PlaylistQuery(nil), server.Pages, "nothing was listed")
}

// TestOwnSource covers the source of gofi's own lists. Without them, it has no source. With them, it is
// a connected source under gofi's key that lists playlists alone, in the orders the lists offer.
func TestOwnSource(t *testing.T) {
	t.Parallel()

	assert.Nil(t, ownSource(nil, playlists.Sorts()))

	lists, sorts := library.NewLists(playlists.NewLibrary(testStore(t), queuetest.Empty, availability.New(testStore(t), os.Stat)), nil, nil), playlists.Sorts()
	src := ownSource(lists, sorts)
	require.NotNil(t, src)
	assert.Same(t, lists, src.Lists)
	assert.Equal(t, source.PlaylistsKey, src.Key)
	assert.True(t, src.PlaylistsOnly)
	assert.Nil(t, src.Browser)
	assert.Equal(t, source.StatusConnected, src.Status)
	assert.Equal(t, playlists.Sorts(), src.PlaylistSorts)

	sorts[0] = catalog.PlaylistTracks
	assert.Equal(t, playlists.DefaultSort, src.PlaylistSorts[0], "the source keeps its own copy")
}

// testStore returns a database of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database, closed when the test ends.
func testStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}
