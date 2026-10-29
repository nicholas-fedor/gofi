// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestSortBy covers choosing an order:
//   - a new order lists the active source again from the top in a new generation.
//   - the order in use does nothing.
//   - an artist's albums keep an order of their own.
//   - an order the source does not offer lists as the most recently added.
func TestSortBy(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	s, lineup := boardState(t)
	s.deps.Active = func() *Source {
		return &Source{Browser: files, Key: source.LocalKey, Name: "Local", Sorts: localSorts()}
	}

	settle(t, s, s.SortBy(media.SortName))

	assert.Equal(t, uint64(2), lineup.gen, "a new order starts a new generation")
	assert.Equal(t, 0, s.Cursor())
	assert.Equal(t, media.SortName, s.Order())
	require.NotEmpty(t, files.Queries)
	assert.Equal(t, media.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize, Sort: media.SortName},
		files.Queries[len(files.Queries)-1])

	assert.Nil(t, s.SortBy(media.SortName), "the order in use lists nothing again")

	settle(t, s, s.SortBy(media.SortPlays))
	assert.Equal(t, media.SortAdded, s.Order(), "an order the source does not offer lists as recently added")
	assert.Equal(t, uint64(3), lineup.gen)

	s.Filter(Artist{Ref: "ar-1", Name: "Air"})
	assert.Nil(t, s.SortBy(media.SortYear), "an artist's albums list by year already")

	settle(t, s, s.SortBy(media.SortArtist))
	assert.Equal(t, media.SortArtist, s.ArtistOrder())
	assert.Equal(t, media.SortPlays, s.order.all, "the order chosen for every album stays")
}

// TestListFavorites covers Favorites only:
//   - it lists the favorites alone in a new generation.
//   - it does nothing while it lists them already.
//   - an order lists every album again.
func TestListFavorites(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	favs := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums()[:4], Total: 4}
	s, lineup := newState(t, files, favs)

	settle(t, s, s.ListFavorites())

	assert.True(t, s.FavoritesOnly())
	assert.Equal(t, uint64(2), lineup.gen)
	assert.Nil(t, s.ListFavorites(), "the favorites list already")

	length, _ := s.Length()
	assert.Equal(t, 4, length)

	settle(t, s, s.SortBy(media.SortAdded))
	assert.False(t, s.FavoritesOnly(), "an order lists every album again")
}
