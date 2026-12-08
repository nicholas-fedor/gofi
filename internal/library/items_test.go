// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// ownItems gives the items of gofi's own playlists, or fails with err.
type ownItems struct {
	// err fails every call when set.
	err error
	// items are the items of every playlist.
	items []queue.Item
}

// errRefused is the failure of a source or a library that refuses.
var errRefused = errors.New("refused")

// The fake gives own playlists' items.
var _ OwnItems = ownItems{err: nil, items: nil}

// Items returns the items, or the failure.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - []queue.Item: the items.
//   - int: 0.
//   - error: o.err.
func (o ownItems) Items(context.Context, int64) ([]queue.Item, int, error) {
	return o.items, 0, o.err
}

// TestPlaylistItems covers loading a playlist's items:
//   - the entries of one of gofi's own playlists, as they are.
//   - a source's tracks as list items, without the ones found unavailable.
//   - a ref no playlist of gofi's own has.
//   - a library and a source that fail.
func TestPlaylistItems(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	entry := queue.Item{Source: source.LocalKey, Ref: "/m/a.flac"}
	own := ownItems{err: nil, items: []queue.Item{entry}}
	mine := catalog.Origin{Source: source.PlaylistsKey, Ref: Ref(7)}

	items, err := PlaylistItems(ctx, nil, nil, own, mine)
	require.NoError(t, err)
	assert.Equal(t, []queue.Item{entry}, items)

	_, err = PlaylistItems(ctx, nil, nil, own, catalog.Origin{Source: source.PlaylistsKey, Ref: "nope"})
	require.ErrorIs(t, err, errBadRef)

	_, err = PlaylistItems(ctx, nil, nil, ownItems{err: errRefused, items: nil}, mine)
	require.ErrorIs(t, err, errRefused)

	tracks := []catalog.Track{
		{Source: "youtube:5", Ref: "v1"}, {Source: "youtube:5", Ref: "v2"}, {Source: "youtube:5", Ref: "v3"},
	}
	liked := catalog.Origin{Source: "youtube:5", Ref: "LL"}
	want := queue.OfList([]catalog.Track{tracks[0], tracks[2]}, liked)

	lister := sourcemocks.NewMockPlaylistBrowser(t)
	lister.EXPECT().PlaylistTracks(mock.Anything, "LL").Return(tracks, nil).Once()

	warm := sourcemocks.NewMockWarmer(t)
	warm.EXPECT().Unavailable(mock.Anything).RunAndReturn(func(ref string) bool { return ref == "v2" })

	items, err = PlaylistItems(ctx, lister, warm, nil, liked)
	require.NoError(t, err)
	assert.Equal(t, want, items, "the video found unavailable is left out")

	refusing := sourcemocks.NewMockPlaylistBrowser(t)
	refusing.EXPECT().PlaylistTracks(mock.Anything, "LL").Return(nil, errRefused).Once()

	_, err = PlaylistItems(ctx, refusing, nil, nil, liked)
	require.ErrorIs(t, err, errRefused)
}
