// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// TestWrapEditor covers the editor of a connection that has one: each change goes to the editor
// behind the cache, then the next listing of the playlists and the next tracks of a playlist ask
// again. The kept albums stay. A failed change drops them too, and a connection without an editor
// gets none.
func TestWrapEditor(t *testing.T) {
	t.Parallel()

	entry := catalog.PlaylistEntry{Track: "t1", Copy: 0}

	// changes lists each change, as a call the editor behind the cache expects and its run.
	changes := []struct {
		name   string
		expect func(edits *mocks.MockPlaylistEditor, err error)
		run    func(ctx context.Context, editor source.PlaylistEditor) error
	}{
		{
			name: "create",
			expect: func(edits *mocks.MockPlaylistEditor, err error) {
				edits.EXPECT().CreatePlaylist(mock.Anything, "Road", []string{"t1"}).Return(catalog.Playlist{}, err).Once()
			},
			run: func(ctx context.Context, editor source.PlaylistEditor) error {
				_, err := editor.CreatePlaylist(ctx, "Road", []string{"t1"})

				return err
			},
		},
		{
			name: "rename",
			expect: func(edits *mocks.MockPlaylistEditor, err error) {
				edits.EXPECT().RenamePlaylist(mock.Anything, "pl-1", "Day").Return(err).Once()
			},
			run: func(ctx context.Context, editor source.PlaylistEditor) error {
				return editor.RenamePlaylist(ctx, "pl-1", "Day")
			},
		},
		{
			name: "delete",
			expect: func(edits *mocks.MockPlaylistEditor, err error) {
				edits.EXPECT().DeletePlaylist(mock.Anything, "pl-1").Return(err).Once()
			},
			run: func(ctx context.Context, editor source.PlaylistEditor) error {
				return editor.DeletePlaylist(ctx, "pl-1")
			},
		},
		{
			name: "add",
			expect: func(edits *mocks.MockPlaylistEditor, err error) {
				edits.EXPECT().AddToPlaylist(mock.Anything, "pl-1", []string{"t1"}).Return(err).Once()
			},
			run: func(ctx context.Context, editor source.PlaylistEditor) error {
				return editor.AddToPlaylist(ctx, "pl-1", []string{"t1"})
			},
		},
		{
			name: "remove",
			expect: func(edits *mocks.MockPlaylistEditor, err error) {
				edits.EXPECT().RemoveFromPlaylist(mock.Anything, "pl-1", []catalog.PlaylistEntry{entry}).Return(err).Once()
			},
			run: func(ctx context.Context, editor source.PlaylistEditor) error {
				return editor.RemoveFromPlaylist(ctx, "pl-1", []catalog.PlaylistEntry{entry})
			},
		},
		{
			name: "move",
			expect: func(edits *mocks.MockPlaylistEditor, err error) {
				edits.EXPECT().MoveInPlaylist(mock.Anything, "pl-1", entry, (*catalog.PlaylistEntry)(nil)).Return(err).Once()
			},
			run: func(ctx context.Context, editor source.PlaylistEditor) error {
				return editor.MoveInPlaylist(ctx, "pl-1", entry, nil)
			},
		},
	}

	for _, change := range changes {
		for _, failure := range []error{nil, errDown} {
			t.Run(change.name, func(t *testing.T) {
				t.Parallel()

				next, lists, edits := newFakeBrowser(), newFakePlaylists(), mocks.NewMockPlaylistEditor(t)
				cached := Wrap(&source.Connection{Browser: next, Lists: lists, Editor: edits}, DefaultTTL, DefaultRows)
				query := catalog.PlaylistQuery{Offset: 0, Limit: 2, Sort: catalog.PlaylistSourceOrder}

				askAll(t, cached, albumsReq("", 0, 10))

				_, err := cached.Lists.Playlists(t.Context(), query)
				require.NoError(t, err)
				_, err = cached.Lists.PlaylistTracks(t.Context(), "pl-1")
				require.NoError(t, err)

				change.expect(edits, failure)
				require.ErrorIs(t, change.run(t.Context(), cached.Editor), failure)

				askAll(t, cached, albumsReq("", 0, 10))

				_, err = cached.Lists.Playlists(t.Context(), query)
				require.NoError(t, err)
				_, err = cached.Lists.PlaylistTracks(t.Context(), "pl-1")
				require.NoError(t, err)

				assert.Equal(t, 1, next.count(albumsReq("", 0, 10)), "the albums stay")
				assert.Equal(t, 2, lists.count(playlistsReq(0, 2, catalog.PlaylistSourceOrder)), "the playlists go")
				assert.Equal(t, 2, lists.count(playlistTracksReq("pl-1")), "the playlist's tracks go")
			})
		}
	}

	bare := Wrap(&source.Connection{Browser: newFakeBrowser(), Lists: newFakePlaylists()}, DefaultTTL, DefaultRows)
	assert.Nil(t, bare.Editor, "a connection without an editor gets none")
}
