// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// favoritesFake answers every query for favorites with its one page, or fails with its error.
type favoritesFake struct {
	// err fails every call when set.
	err error
	// asked are the kind, the key, and the page each call asked for.
	asked []string
	// page is what every call returns.
	page catalog.Page[favorites.Favorite]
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
//   - catalog.Page[favorites.Favorite]: the page.
//   - error: f.err.
func (f *favoritesFake) From(
	_ context.Context, kind favorites.Kind, key string, query catalog.ListQuery,
) (catalog.Page[favorites.Favorite], error) {
	f.asked = append(f.asked, fmt.Sprintf("%s %s %d+%d", kind, key, query.Offset, query.Limit))

	return f.page, f.err
}

// TestUpdate covers the view taking in its own pages. The count of a listing whose total is
// known is kept as the source's track count. Every other message is left to the caller.
func TestUpdate(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 3, 3)
	state, lineup, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser))

	require.NotNil(t, openActive(state))

	page := catalog.Page[catalog.Track]{Items: library.TrackListing(source.LocalKey, 3), Total: 3}
	cmd, ok := state.Update(pageMsg{Err: nil, Key: source.LocalKey, Page: page, Index: 0, Gen: 1})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "Track 0", firstTrackRow(t, state))
	assert.Equal(t, map[string]int{source.LocalKey: 3}, lineup.tallies)

	_, ok = state.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	assert.False(t, ok, "other messages are not the view's")
}

// TestPlayNext covers Play next, which has the track under the cursor play right after what plays,
// and does nothing with no track loaded.
func TestPlayNext(t *testing.T) {
	t.Parallel()

	state, browser, ctrl := shownTracks(t, 250, 250)

	cmd, _ := press(state, "j")
	require.Nil(t, cmd)

	ctrl.EXPECT().PlayNext(mock.Anything, []queue.Item{queue.ItemOf(browser.Listing[1])}).Return(nil).Once()

	cmd, ok := state.Update(view.PlayNextMsg{})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	empty, _, _ := newTestTracks(t, boardRows)
	cmd, ok = empty.Update(view.PlayNextMsg{})
	assert.True(t, ok)
	assert.Nil(t, cmd, "no track, nothing to play next")
}

// TestFavoriteBrowser covers the listing of a source's favorite tracks:
//   - every favorite read and then the page cut from them in the order asked, with their count.
//   - favorites that cannot be listed.
func TestFavoriteBrowser(t *testing.T) {
	t.Parallel()

	angel := favorites.Favorite{Source: source.LocalKey, Ref: "/m/angel.flac", Title: "Angel", Kind: favorites.KindTrack}
	tear := favorites.Favorite{Source: source.LocalKey, Ref: "/m/tear.flac", Title: "Teardrop", Kind: favorites.KindTrack}
	lister := &favoritesFake{err: nil, asked: nil, page: catalog.Page[favorites.Favorite]{
		Items: []favorites.Favorite{tear, angel}, Total: 2,
	}}
	browser := favoriteTracks{lister: lister, articles: catalog.DefaultArticles, key: source.LocalKey}

	page, err := browser.Tracks(t.Context(), catalog.TrackQuery{Offset: 1, Limit: 1, Sort: catalog.TrackTitle})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	assert.Equal(t, []catalog.Track{tear.AsTrack()}, page.Items, "Teardrop follows Angel by title")
	assert.Equal(t, []string{"track " + source.LocalKey + " 0+0"}, lister.asked, "every favorite is read")

	lister.err = errFavorites

	_, err = browser.Tracks(t.Context(), catalog.TrackQuery{})
	require.ErrorIs(t, err, errFavorites)
}
