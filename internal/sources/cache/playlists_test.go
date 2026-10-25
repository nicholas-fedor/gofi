// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// fakePlaylists is a [sources.PlaylistBrowser] whose answers follow from each request alone. It
// counts the calls for each request and can fail every call.
type fakePlaylists struct {
	// calls counts the calls by request.
	calls map[request]int
	// fail, when set, is returned by every call.
	fail error
	// mu guards calls and fail.
	mu sync.Mutex
}

var _ sources.PlaylistBrowser = (*fakePlaylists)(nil)

// newFakePlaylists returns a fake playlist listing that answers every call.
//
// Returns:
//   - *fakePlaylists: the fake.
func newFakePlaylists() *fakePlaylists {
	return &fakePlaylists{calls: map[request]int{}, fail: nil, mu: sync.Mutex{}}
}

// PlaylistTracks counts the call and returns two tracks of the playlist.
//
// Parameters:
//   - _: unused.
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: the injected failure.
func (f *fakePlaylists) PlaylistTracks(_ context.Context, playlist string) ([]media.Track, error) {
	err := f.called(playlistTracksReq(playlist))
	if err != nil {
		return nil, err
	}

	return []media.Track{
		{Source: "fake", Ref: playlist + "/1", Title: "Opener"}, {Source: "fake", Ref: playlist + "/2", Title: "Closer"},
	}, nil
}

// Playlists counts the call and returns the page of a listing of fakeTotal playlists.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - media.Page[media.Playlist]: the page.
//   - error: the injected failure.
func (f *fakePlaylists) Playlists(_ context.Context, q media.ListQuery) (media.Page[media.Playlist], error) {
	req := playlistsReq(q.Offset, q.Limit)

	err := f.called(req)
	if err != nil {
		return media.Page[media.Playlist]{}, err
	}

	return fakePage(req, func(n int) media.Playlist {
		return media.Playlist{Source: "fake", Ref: "pl-" + strconv.Itoa(n), Title: "Playlist " + strconv.Itoa(n), Count: n}
	}), nil
}

// called records a call for req.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - error: the injected failure, or nil.
func (f *fakePlaylists) called(req request) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls[req]++

	return f.fail
}

// count returns how many calls asked for req.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - int: the number of calls.
func (f *fakePlaylists) count(req request) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[req]
}

// playlistsReq returns the request for one page of playlists.
//
// Parameters:
//   - offset: how many playlists come before the page.
//   - limit: the most playlists the page holds.
//
// Returns:
//   - request: the request.
func playlistsReq(offset, limit int) request {
	return request{ref: "", offset: offset, limit: limit, sort: media.SortAdded, kind: kindPlaylists}
}

// playlistTracksReq returns the request for the tracks of a playlist.
//
// Parameters:
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - request: the request.
func playlistTracksReq(playlist string) request {
	return request{ref: playlist, offset: 0, limit: 0, sort: media.SortAdded, kind: kindPlaylistTracks}
}

// TestWrapPlaylists covers the cache Wrap returns implementing the playlist listing exactly
// when the browser behind it does, beside each mix of the other listings, and keeping Refresh.
func TestWrapPlaylists(t *testing.T) {
	t.Parallel()

	// tests lists the browser behind the cache in each case and the listings it offers.
	tests := []struct {
		// hide shows the cache only some listings, by embedding them in an anonymous struct.
		hide func(f *fakeBrowser, p *fakePlaylists) sources.Browser
		// name names the case.
		name string
		// artists is whether the browser lists its artists.
		artists bool
		// tracks is whether the browser lists its tracks.
		tracks bool
		// playlists is whether the browser lists its playlists.
		playlists bool
	}{
		{
			name: "no playlists",
			hide: func(f *fakeBrowser, _ *fakePlaylists) sources.Browser { return struct{ sources.Browser }{f} },
		},
		{
			name: "playlists only", playlists: true,
			hide: func(f *fakeBrowser, p *fakePlaylists) sources.Browser {
				return struct {
					sources.Browser
					sources.PlaylistBrowser
				}{f, p}
			},
		},
		{
			name: "artists and playlists", artists: true, playlists: true,
			hide: func(f *fakeBrowser, p *fakePlaylists) sources.Browser {
				return struct {
					sources.Browser
					sources.ArtistBrowser
					sources.PlaylistBrowser
				}{f, f, p}
			},
		},
		{
			name: "tracks and playlists", tracks: true, playlists: true,
			hide: func(f *fakeBrowser, p *fakePlaylists) sources.Browser {
				return struct {
					sources.Browser
					sources.TrackBrowser
					sources.PlaylistBrowser
				}{f, f, p}
			},
		},
		{
			name: "every listing", artists: true, tracks: true, playlists: true,
			hide: func(f *fakeBrowser, p *fakePlaylists) sources.Browser {
				return struct {
					*fakeBrowser
					sources.PlaylistBrowser
				}{f, p}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next, lists := newFakeBrowser(), newFakePlaylists()
			cached := Wrap(tt.hide(next, lists), DefaultTTL, DefaultSize)

			_, artists := cached.(sources.ArtistBrowser)
			_, tracks := cached.(sources.TrackBrowser)
			lister, playlists := cached.(sources.PlaylistBrowser)
			_, refreshes := cached.(interface{ Refresh() })

			assert.Equal(t, tt.artists, artists, "lists artists")
			assert.Equal(t, tt.tracks, tracks, "lists tracks")
			assert.Equal(t, tt.playlists, playlists, "lists playlists")
			assert.True(t, refreshes, "refreshes")

			askAll(t, cached, albumsReq("", 0, 10), albumsReq("", 0, 10))
			assert.Equal(t, 1, next.count(albumsReq("", 0, 10)))

			if tt.playlists {
				for range 2 {
					_, err := lister.Playlists(t.Context(), media.ListQuery{Offset: 0, Limit: 10})
					require.NoError(t, err)
				}

				assert.Equal(t, 1, lists.count(playlistsReq(0, 10)))
			}
		})
	}
}

// TestWrapPlaylistHitsAndRefresh covers the cache asking for each page of playlists and each
// playlist's tracks once and answering repeats itself, a playlist's tracks never standing in for
// an album's with the same Ref, Refresh dropping the playlist answers, and failures never kept.
func TestWrapPlaylistHitsAndRefresh(t *testing.T) {
	t.Parallel()

	next, lists := newFakeBrowser(), newFakePlaylists()
	cached := Wrap(struct {
		*fakeBrowser
		sources.PlaylistBrowser
	}{next, lists}, DefaultTTL, DefaultSize)

	lister, ok := cached.(sources.PlaylistBrowser)
	require.True(t, ok)

	first := media.ListQuery{Offset: 0, Limit: 2}
	second := media.ListQuery{Offset: 2, Limit: 2}

	page, err := lister.Playlists(t.Context(), first)
	require.NoError(t, err)
	assert.Equal(t, fakeTotal, page.Total)
	assert.Equal(t, []string{"pl-0", "pl-1"}, []string{page.Items[0].Ref, page.Items[1].Ref})

	page.Items[0].Title = "scribbled"

	again, err := lister.Playlists(t.Context(), first)
	require.NoError(t, err)
	assert.Equal(t, "Playlist 0", again.Items[0].Title, "the cache keeps its own copy")

	_, err = lister.Playlists(t.Context(), second)
	require.NoError(t, err)
	assert.Equal(t, 1, lists.count(playlistsReq(0, 2)))
	assert.Equal(t, 1, lists.count(playlistsReq(2, 2)))

	for range 2 {
		tracks, tracksErr := lister.PlaylistTracks(t.Context(), "pl-1")
		require.NoError(t, tracksErr)
		assert.Len(t, tracks, 2)
	}

	assert.Equal(t, 1, lists.count(playlistTracksReq("pl-1")))

	albumTracks, err := cached.AlbumTracks(t.Context(), "pl-1")
	require.NoError(t, err)
	assert.Equal(t, answerTo(tracksReq("pl-1")).tracks, albumTracks, "an album's tracks are not a playlist's")

	refresher, ok := cached.(interface{ Refresh() })
	require.True(t, ok)
	refresher.Refresh()

	_, err = lister.Playlists(t.Context(), first)
	require.NoError(t, err)
	_, err = lister.PlaylistTracks(t.Context(), "pl-1")
	require.NoError(t, err)
	assert.Equal(t, 2, lists.count(playlistsReq(0, 2)), "Refresh drops the playlist pages")
	assert.Equal(t, 2, lists.count(playlistTracksReq("pl-1")), "Refresh drops the playlist tracks")

	lists.mu.Lock()
	lists.fail = errDown
	lists.mu.Unlock()

	for range 2 {
		_, err = lister.Playlists(t.Context(), media.ListQuery{Offset: 4, Limit: 2})
		require.ErrorIs(t, err, errDown)

		_, err = lister.PlaylistTracks(t.Context(), "pl-9")
		require.ErrorIs(t, err, errDown)
	}

	assert.Equal(t, 2, lists.count(playlistsReq(4, 2)), "failures are not kept")
	assert.Equal(t, 2, lists.count(playlistTracksReq("pl-9")), "failures are not kept")
}
