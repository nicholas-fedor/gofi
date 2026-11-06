// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// favoritesFake lists the favorites it was asked for from the page it holds, or fails with err.
type favoritesFake struct {
	// err fails every call when set.
	err error
	// asked are the kind, the key and the page each call asked for.
	asked []string
	// page is what every call returns.
	page media.Page[favorites.Favorite]
}

// errFavorites is the failure of a favorites query.
var errFavorites = errors.New("favorites query failed")

// The fake serves the favorite tracks' tests.
var _ view.FavoriteLister = (*favoritesFake)(nil)

// From records what it was asked and returns the page, or err.
//
// Parameters:
//   - _: unused.
//   - kind: the kind.
//   - key: the source's key.
//   - query: the page asked for.
//
// Returns:
//   - media.Page[favorites.Favorite]: the page.
//   - error: f.err.
func (f *favoritesFake) From(
	_ context.Context, kind favorites.Kind, key string, query media.ListQuery,
) (media.Page[favorites.Favorite], error) {
	f.asked = append(f.asked, fmt.Sprintf("%s %s %d+%d", kind, key, query.Offset, query.Limit))

	return f.page, f.err
}

// TestFavoriteBrowser covers the listing of a source's favorite tracks:
//   - the page the favorites give, as tracks, with their total.
//   - the page asked of the source's favorite tracks.
//   - favorites that cannot be listed.
func TestFavoriteBrowser(t *testing.T) {
	t.Parallel()

	angel := favorites.Favorite{Source: source.LocalKey, Ref: "/m/angel.flac", Title: "Angel", Kind: favorites.KindTrack}
	lister := &favoritesFake{err: nil, asked: nil, page: media.Page[favorites.Favorite]{
		Items: []favorites.Favorite{angel}, Total: 2,
	}}

	page, err := favoriteTracks{lister: lister, key: source.LocalKey}.Tracks(t.Context(), media.ListQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	assert.Equal(t, []media.Track{angel.AsTrack()}, page.Items)
	assert.Equal(t, []string{"track " + source.LocalKey + " 1+1"}, lister.asked)

	lister.err = errFavorites

	_, err = favoriteTracks{lister: lister, key: source.LocalKey}.Tracks(t.Context(), media.ListQuery{})
	require.ErrorIs(t, err, errFavorites)
}
