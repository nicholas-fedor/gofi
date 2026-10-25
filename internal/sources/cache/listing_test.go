// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// The fake browser offers both listings.
var (
	_ sources.ArtistBrowser = (*fakeBrowser)(nil)
	_ sources.TrackBrowser  = (*fakeBrowser)(nil)
)

// TestWrap covers the cache Wrap returns implementing each optional listing only when the
// browser behind it does, keeping Refresh either way, and caching every method it has.
func TestWrap(t *testing.T) {
	t.Parallel()

	// tests lists the browser behind the cache in each case and the listings it offers.
	tests := []struct {
		// hide shows the cache only some methods of the fake, by embedding it in an anonymous struct.
		hide func(f *fakeBrowser) sources.Browser
		// name names the case.
		name string
		// artists is whether the browser lists its artists.
		artists bool
		// tracks is whether the browser lists its tracks.
		tracks bool
	}{
		{
			name: "a browser alone", artists: false, tracks: false,
			hide: func(f *fakeBrowser) sources.Browser { return struct{ sources.Browser }{f} },
		},
		{
			name: "a browser that lists artists", artists: true, tracks: false,
			hide: func(f *fakeBrowser) sources.Browser {
				return struct {
					sources.Browser
					sources.ArtistBrowser
				}{f, f}
			},
		},
		{
			name: "a browser that lists tracks", artists: false, tracks: true,
			hide: func(f *fakeBrowser) sources.Browser {
				return struct {
					sources.Browser
					sources.TrackBrowser
				}{f, f}
			},
		},
		{
			name: "a browser that lists both", artists: true, tracks: true,
			hide: func(f *fakeBrowser) sources.Browser { return f },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := Wrap(tt.hide(next), DefaultTTL, DefaultSize)

			_, artists := cached.(sources.ArtistBrowser)
			_, tracks := cached.(sources.TrackBrowser)
			_, refreshes := cached.(interface{ Refresh() })

			assert.Equal(t, tt.artists, artists, "lists artists")
			assert.Equal(t, tt.tracks, tracks, "lists tracks")
			assert.True(t, refreshes, "refreshes")

			if !tt.artists && !tt.tracks {
				assert.IsType(t, &Browser{}, cached)
			}

			reqs := []request{albumsReq("", 0, 10), tracksReq("al-1")}
			if tt.artists {
				reqs = append(reqs, artistsReq(0, 10))
			}

			if tt.tracks {
				reqs = append(reqs, trackPageReq(0, 10))
			}

			askAll(t, cached, append(reqs, reqs...)...)

			want := map[request]int{}
			for _, req := range reqs {
				want[req] = 1
			}

			assert.Equal(t, want, next.counts())
		})
	}
}

// TestWrapHitsAndMisses covers the cache asking for each listing page once and answering
// repeats itself. Pages differ by offset and limit, album pages by their order too, a page past
// the end is kept like any other, and the listings never stand in for each other, even for
// pages with the same offset and limit.
func TestWrapHitsAndMisses(t *testing.T) {
	t.Parallel()

	artists, tracks := artistsReq(0, 10), trackPageReq(0, 10)
	byYear := request{ref: "", offset: 0, limit: 10, sort: media.SortYear, kind: kindAlbums}
	random := request{ref: "", offset: 0, limit: 10, sort: media.SortRandom, kind: kindAlbums}

	// tests lists the requests each case makes in order.
	tests := []struct {
		// name names the case.
		name string
		// reqs are the requests made in order.
		reqs []request
	}{
		{name: "a repeated artists page is asked for once", reqs: []request{artists, artists, artists}},
		{name: "a repeated tracks page is asked for once", reqs: []request{tracks, tracks, tracks}},
		{
			name: "pages at other offsets or with other limits are apart",
			reqs: []request{
				artists, artistsReq(10, 10), artistsReq(0, 5), tracks, trackPageReq(10, 10), trackPageReq(0, 5),
				artists, artistsReq(10, 10), artistsReq(0, 5), tracks, trackPageReq(10, 10), trackPageReq(0, 5),
			},
		},
		{
			name: "a page past the end is kept",
			reqs: []request{
				artistsReq(fakeTotal, 10), trackPageReq(fakeTotal, 10),
				artistsReq(fakeTotal, 10), trackPageReq(fakeTotal, 10),
			},
		},
		{
			name: "listings with one offset and limit stay apart",
			reqs: []request{albumsReq("", 0, 10), artists, tracks, albumsReq("", 0, 10), artists, tracks},
		},
		{
			name: "album pages in other orders stay apart",
			reqs: []request{albumsReq("", 0, 10), byYear, random, albumsReq("", 0, 10), byYear, random},
		},
		{
			name: "the track listing and an album's tracks stay apart",
			reqs: []request{trackPageReq(0, 0), tracksReq(""), trackPageReq(0, 0), tracksReq("")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := Wrap(next, DefaultTTL, DefaultSize)

			askAll(t, cached, tt.reqs...)

			want := map[request]int{}
			for _, req := range tt.reqs {
				want[req] = 1
			}

			assert.Equal(t, want, next.counts())
		})
	}
}

// TestWrapRefreshAndTTL covers listing pages going stale like other answers: Refresh drops
// them, and so does the time to live passing. The clock is the fake one of a synctest bubble.
func TestWrapRefreshAndTTL(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		next := newFakeBrowser()
		cached := Wrap(next, time.Minute, DefaultSize)
		reqs := []request{artistsReq(0, 10), trackPageReq(0, 10)}

		refresher, ok := cached.(interface{ Refresh() })
		require.True(t, ok)

		askAll(t, cached, reqs...)
		refresher.Refresh()
		askAll(t, cached, reqs...)
		time.Sleep(time.Minute - time.Nanosecond)
		askAll(t, cached, reqs...)
		time.Sleep(time.Nanosecond)
		askAll(t, cached, reqs...)

		assert.Equal(t, map[request]int{reqs[0]: 3, reqs[1]: 3}, next.counts())
	})
}

// TestWrapDoesNotKeepFailures covers an error from a listing reaching the caller unchanged and
// the answer to a canceled listing call reaching the caller as given, with neither kept.
func TestWrapDoesNotKeepFailures(t *testing.T) {
	t.Parallel()

	// tests lists how each case's first asks go wrong.
	tests := []struct {
		// fail is what next fails the first asks with, or nil.
		fail error
		// name names the case.
		name string
		// cancel cancels the first asks' context before they are made.
		cancel bool
	}{
		{name: "an error is not kept", fail: errDown, cancel: false},
		{name: "a canceled call's answer is not kept", fail: nil, cancel: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := Wrap(next, time.Minute, 16)
			reqs := []request{artistsReq(0, 10), trackPageReq(0, 10)}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if tt.cancel {
				cancel()
			}

			next.failWith(tt.fail)

			for _, req := range reqs {
				got, err := ask(ctx, cached, req)
				if tt.fail == nil {
					require.NoError(t, err)
					assert.Equal(t, answerTo(req), got)

					continue
				}

				require.EqualError(t, err, tt.fail.Error())
				require.ErrorIs(t, err, tt.fail)
				assert.Zero(t, got)
			}

			next.failWith(nil)
			askAll(t, cached, append(reqs, reqs...)...)

			assert.Equal(t, map[request]int{reqs[0]: 2, reqs[1]: 2}, next.counts())
		})
	}
}

// TestWrapCopies covers the cache copying listing pages in and out. Changing what a call
// returned, on the miss or on a hit, does not change what later calls get.
func TestWrapCopies(t *testing.T) {
	t.Parallel()

	// tests lists the request of each case.
	tests := []struct {
		// name names the case.
		name string
		// req is the request.
		req request
	}{
		{name: "artists", req: artistsReq(0, 3)},
		{name: "tracks", req: trackPageReq(0, 3)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := tt.req

			next := newFakeBrowser()
			cached := Wrap(next, time.Minute, 16)

			for i := range 3 {
				got, err := ask(t.Context(), cached, req)
				require.NoError(t, err)
				require.Equal(t, answerTo(req), got, "answer to call %d", i)

				scribble(&got)
			}

			assert.Equal(t, 1, next.count(req))
		})
	}
}

// Artists counts the call and returns the page [answerTo] gives.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - media.Page[media.Artist]: the page.
//   - error: the injected failure.
func (f *fakeBrowser) Artists(_ context.Context, q media.ListQuery) (media.Page[media.Artist], error) {
	req := artistsReq(q.Offset, q.Limit)

	err := f.called(req)
	if err != nil {
		return media.Page[media.Artist]{}, err
	}

	return answerTo(req).artists, nil
}

// Tracks counts the call and returns the page [answerTo] gives.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - media.Page[media.Track]: the page.
//   - error: the injected failure.
func (f *fakeBrowser) Tracks(_ context.Context, q media.ListQuery) (media.Page[media.Track], error) {
	req := trackPageReq(q.Offset, q.Limit)

	err := f.called(req)
	if err != nil {
		return media.Page[media.Track]{}, err
	}

	return answerTo(req).trackPage, nil
}

// artistsReq returns the request for one page of artists.
//
// Parameters:
//   - offset: how many artists come before the page.
//   - limit: the most artists the page holds.
//
// Returns:
//   - request: the request.
func artistsReq(offset, limit int) request {
	return request{ref: "", offset: offset, limit: limit, kind: kindArtists}
}

// trackPageReq returns the request for one page of the track listing.
//
// Parameters:
//   - offset: how many tracks come before the page.
//   - limit: the most tracks the page holds.
//
// Returns:
//   - request: the request.
func trackPageReq(offset, limit int) request {
	return request{ref: "", offset: offset, limit: limit, kind: kindTracks}
}
