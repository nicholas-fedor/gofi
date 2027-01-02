// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakePlaylists is a [source.PlaylistBrowser] whose answers follow from each request alone. It
// counts the calls for each request and can fail every call.
type fakePlaylists struct {
	// calls counts the calls by request.
	calls map[request]int
	// fail, when set, is returned by every call.
	fail error
	// mu guards calls and fail.
	mu sync.Mutex
}

// indexedArtists is a [source.ArtistBrowser] that cuts its pages from an index it keeps, as a Subsonic
// server does.
type indexedArtists struct {
	// next answers each page.
	next *fakeBrowser
	// index is the kept index.
	index Kept[int]
	// reads counts how often the index was read.
	reads int
}

// The fake browser offers both listings.
var (
	_ source.ArtistBrowser = (*fakeBrowser)(nil)
	_ source.TrackBrowser  = (*fakeBrowser)(nil)
)

var _ source.PlaylistBrowser = (*fakePlaylists)(nil)

var _ source.ArtistBrowser = (*indexedArtists)(nil)

// TestWrap covers the connection Wrap returns keeping each listing exactly when the connection
// behind it has it. The connection gains Refresh either way and caches every method it has.
func TestWrap(t *testing.T) {
	t.Parallel()

	// tests lists the connection behind the cache in each case and the listings it has.
	tests := []struct {
		// conn returns the connection over the fake, with some of its listings.
		conn func(f *fakeBrowser) source.Connection
		// name names the case.
		name string
		// artists is whether the connection lists its artists.
		artists bool
		// tracks is whether the connection lists its tracks.
		tracks bool
	}{
		{
			name: "a browser alone", artists: false, tracks: false,
			conn: func(f *fakeBrowser) source.Connection { return source.Connection{Browser: f} },
		},
		{
			name: "a browser that lists artists", artists: true, tracks: false,
			conn: func(f *fakeBrowser) source.Connection { return source.Connection{Browser: f, Artists: f} },
		},
		{
			name: "a browser that lists tracks", artists: false, tracks: true,
			conn: func(f *fakeBrowser) source.Connection { return source.Connection{Browser: f, Tracks: f} },
		},
		{name: "a browser that lists both", artists: true, tracks: true, conn: listing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := Wrap(new(tt.conn(next)), DefaultTTL, DefaultRows)

			assert.Equal(t, tt.artists, cached.Artists != nil, "lists artists")
			assert.Equal(t, tt.tracks, cached.Tracks != nil, "lists tracks")
			assert.Nil(t, cached.Lists, "lists no playlists")
			assert.NotNil(t, cached.Refresh, "refreshes")
			assert.Nil(t, cached.Test, "has no test")
			assert.IsType(t, &browser{}, cached.Browser)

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

// TestWrapHitsAndMisses covers the cache asking for each listing page once and answering repeats
// itself.
//
// Pages differ by offset and limit, and album pages by their order too. A page past the end is kept
// like any other. A page of one listing is never returned for another listing, even when the offset
// and limit are the same.
func TestWrapHitsAndMisses(t *testing.T) {
	t.Parallel()

	artists, tracks := artistsReq(0, 10), trackPageReq(0, 10)
	byYear, random := albumsReq("", 0, 10), albumsReq("", 0, 10)
	byYear.albums.Sort, random.albums.Sort = catalog.SortYear, catalog.SortRandom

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
			cached := Wrap(new(listing(next)), DefaultTTL, DefaultRows)

			askAll(t, cached, tt.reqs...)

			want := map[request]int{}
			for _, req := range tt.reqs {
				want[req] = 1
			}

			assert.Equal(t, want, next.counts())
		})
	}
}

// TestWrapRefreshAndTTL covers listing pages going stale like other answers, both on a refresh and
// once their time to live passes. The clock is the fake one of a synctest bubble.
func TestWrapRefreshAndTTL(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		next := newFakeBrowser()
		cached := Wrap(new(listing(next)), time.Minute, DefaultRows)
		reqs := []request{artistsReq(0, 10), trackPageReq(0, 10)}

		askAll(t, cached, reqs...)
		cached.Refresh()
		askAll(t, cached, reqs...)
		time.Sleep(time.Minute - time.Nanosecond)
		askAll(t, cached, reqs...)
		time.Sleep(time.Nanosecond)
		askAll(t, cached, reqs...)

		assert.Equal(t, map[request]int{reqs[0]: 3, reqs[1]: 3}, next.counts())
	})
}

// TestWrapExpiresWithKept covers a page a source cuts from a lookup it keeps. The page goes stale with
// the lookup, even when it was cut a second before then. A page that used no lookup is fresh for its
// whole time to live. The clock is the fake one of a synctest bubble.
func TestWrapExpiresWithKept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		next := newFakeBrowser()
		indexed := &indexedArtists{next: next, index: Kept[int]{}, reads: 0}
		cached := Wrap(&source.Connection{Browser: next, Artists: indexed, Tracks: next}, DefaultTTL, DefaultRows)
		early, late, live := artistsReq(0, 10), artistsReq(10, 10), trackPageReq(0, 10)

		askAll(t, cached, early)
		time.Sleep(DefaultTTL - time.Second)
		askAll(t, cached, early, late, live)
		assert.Equal(t, 1, indexed.reads, "both pages come from one reading")

		time.Sleep(time.Second)
		askAll(t, cached, early, late, live)

		assert.Equal(t, 2, indexed.reads)
		assert.Equal(t, map[request]int{early: 2, late: 2, live: 1}, next.counts())
	})
}

// TestWrapDropsRenewed covers the pages a source cuts from a lookup it fetches again. Every page then comes
// from the new lookup. A page that used no lookup stays, also when its answer arrives after the fetch.
func TestWrapDropsRenewed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		next := newFakeBrowser()
		indexed := &indexedArtists{next: next, index: Kept[int]{}, reads: 0}
		conn := Wrap(&source.Connection{Browser: next, Artists: indexed, Tracks: next}, DefaultTTL, DefaultRows)
		first, second, live := artistsReq(0, 10), artistsReq(10, 10), trackPageReq(0, 10)

		askAll(t, conn, first)

		var wg sync.WaitGroup

		hold := next.holdCalls()

		wg.Go(func() {
			_, err := ask(t.Context(), conn, live)
			assert.NoError(t, err)
		})
		synctest.Wait()

		_, err := indexed.index.Renew(t.Context(), indexed.read)
		require.NoError(t, err)
		close(hold)
		wg.Wait()

		askAll(t, conn, first, second, live)

		assert.Equal(t, 2, indexed.reads)
		assert.Equal(t, 2, next.count(first), "both pages come from the new index")
		assert.Equal(t, 1, next.count(live))
	})
}

// TestWrapServiceStatus covers a service that goes down after a listing. The listing from memory leaves the
// service offline.
func TestWrapServiceStatus(t *testing.T) {
	t.Parallel()

	next := newFakeBrowser()
	conn := Wrap(&source.Connection{
		Browser: next, Artists: &indexedArtists{next: next, index: Kept[int]{}, reads: 0},
		Check: func(context.Context) error { return errDown },
	}, DefaultTTL, DefaultRows)

	askAll(t, conn, artistsReq(0, 10))
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())

	require.ErrorIs(t, conn.Check(t.Context()), errDown)
	askAll(t, conn, artistsReq(0, 10))
	assert.Equal(t, source.StatusOffline, conn.ServiceStatus())
}

// TestWrapRefreshForgets covers the wrapped Refresh, which runs the connection's own, such as a server's
// Forget. A call made while the connection forgets can get an old answer, and the refresh drops it too.
func TestWrapRefreshForgets(t *testing.T) {
	t.Parallel()

	var cached source.Connection

	next, req := newFakeBrowser(), artistsReq(0, 10)
	conn := listing(next)
	conn.Refresh = func() { askAll(t, cached, req) }

	cached = Wrap(&conn, time.Minute, DefaultRows)
	cached.Refresh()
	askAll(t, cached, req)

	assert.Equal(t, 2, next.count(req), "the refresh drops the answer from before the connection forgot")
}

// TestWrapTestRefreshes covers the wrapped Test, which refreshes first. The connection's own Test then
// finds nothing kept, and the listings after it are new ones.
func TestWrapTestRefreshes(t *testing.T) {
	t.Parallel()

	next, req, forgot := newFakeBrowser(), artistsReq(0, 10), false
	conn := listing(next)
	conn.Refresh = func() { forgot = true }
	conn.Test = func(context.Context) (source.Tested, error) {
		assert.True(t, forgot, "the connection forgets before its test")

		return source.Tested{User: "nick"}, errDown
	}

	cached := Wrap(&conn, time.Minute, DefaultRows)
	askAll(t, cached, req)

	tested, err := cached.Test(t.Context())
	require.ErrorIs(t, err, errDown)
	assert.Equal(t, source.Tested{User: "nick"}, tested)

	askAll(t, cached, req)
	assert.Equal(t, 2, next.count(req))
}

// TestWrapDoesNotKeepFailures covers the cache returning an error from a listing unchanged, and a
// canceled listing call returning the answer as the listing gave it, without keeping either.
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
			cached := Wrap(new(listing(next)), time.Minute, DefaultRows)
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

// TestWrapCopies covers the cache copying listing pages in and out. Changing what a call returned,
// on the miss or on a hit, does not change what later calls get.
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
			cached := Wrap(new(listing(next)), time.Minute, DefaultRows)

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

// Artists counts the call and returns the queried page, out of 1,000 artists.
//
// Parameters:
//   - q: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page.
//   - error: the injected failure.
func (f *fakeBrowser) Artists(_ context.Context, q catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	req := request{artists: q, kind: kindArtists}

	err := f.called(req)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return answerTo(req).artists, nil
}

// Tracks counts the call and returns the queried page, out of 1,000 tracks.
//
// Parameters:
//   - q: the page to return, in its order.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page.
//   - error: the injected failure.
func (f *fakeBrowser) Tracks(_ context.Context, q catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	req := request{tracks: q, kind: kindTracks}

	err := f.called(req)
	if err != nil {
		return catalog.Page[catalog.Track]{}, err
	}

	return answerTo(req).trackPage, nil
}

// artistsReq returns the request for one page of artists.
//
// Parameters:
//   - offset: how many artists come before the page.
//   - limit: the most artists on the page.
//
// Returns:
//   - request: the request.
func artistsReq(offset, limit int) request {
	return request{artists: catalog.ArtistQuery{Offset: offset, Limit: limit}, kind: kindArtists}
}

// trackPageReq returns the request for one page of the track listing.
//
// Parameters:
//   - offset: how many tracks come before the page.
//   - limit: the most tracks on the page.
//
// Returns:
//   - request: the request.
func trackPageReq(offset, limit int) request {
	return request{tracks: catalog.TrackQuery{Offset: offset, Limit: limit}, kind: kindTracks}
}

// Artists reads the index when none is kept, and returns the queried page.
//
// Parameters:
//   - ctx: the context of the call.
//   - q: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page.
//   - error: the failure of the index or the page.
func (a *indexedArtists) Artists(
	ctx context.Context, q catalog.ArtistQuery,
) (catalog.Page[catalog.Artist], error) {
	_, err := a.index.Load(ctx, a.read)
	if err != nil {
		return catalog.Page[catalog.Artist]{}, err
	}

	return a.next.Artists(ctx, q)
}

// read reads the index, which the service answers.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - int: how often the index was read.
//   - error: always nil.
func (a *indexedArtists) read(ctx context.Context) (int, error) {
	a.reads++

	source.Answered(ctx)

	return a.reads, nil
}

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
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the injected failure.
func (f *fakePlaylists) PlaylistTracks(_ context.Context, playlist string) ([]catalog.Track, error) {
	err := f.called(playlistTracksReq(playlist))
	if err != nil {
		return nil, err
	}

	return []catalog.Track{
		{Source: "fake", Ref: playlist + "/1", Title: "Opener"}, {Source: "fake", Ref: playlist + "/2", Title: "Closer"},
	}, nil
}

// Playlists counts the call and returns the page of a listing of 1,000 playlists.
//
// Parameters:
//   - q: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the page.
//   - error: the injected failure.
func (f *fakePlaylists) Playlists(_ context.Context, q catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	req := request{playlists: q, kind: kindPlaylists}

	err := f.called(req)
	if err != nil {
		return catalog.Page[catalog.Playlist]{}, err
	}

	return fakePage(q.Offset, q.Limit, func(n int) catalog.Playlist {
		return catalog.Playlist{Source: "fake", Ref: "pl-" + strconv.Itoa(n), Title: "Playlist " + strconv.Itoa(n), Count: n, Smart: false, ReadOnly: false}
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
//   - limit: the most playlists on the page.
//   - order: the order of the listing.
//
// Returns:
//   - request: the request.
func playlistsReq(offset, limit int, order catalog.PlaylistSort) request {
	return request{playlists: catalog.PlaylistQuery{Offset: offset, Limit: limit, Sort: order}, kind: kindPlaylists}
}

// playlistTracksReq returns the request for the tracks of a playlist.
//
// Parameters:
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - request: the request.
func playlistTracksReq(playlist string) request {
	return request{ref: playlist, kind: kindPlaylistTracks}
}

// TestWrapPlaylists covers the connection Wrap returns keeping the playlist listing exactly when
// the connection behind it has it, beside each mix of the other listings, and gaining Refresh too.
func TestWrapPlaylists(t *testing.T) {
	t.Parallel()

	// tests lists the connection behind the cache in each case and the listings it has.
	tests := []struct {
		// conn returns the connection over the fakes, with some of their listings.
		conn func(f *fakeBrowser, p *fakePlaylists) source.Connection
		// name names the case.
		name string
		// artists is whether the connection lists its artists.
		artists bool
		// tracks is whether the connection lists its tracks.
		tracks bool
		// playlists is whether the connection lists its playlists.
		playlists bool
	}{
		{
			name: "no playlists",
			conn: func(f *fakeBrowser, _ *fakePlaylists) source.Connection { return source.Connection{Browser: f} },
		},
		{
			name: "playlists only", playlists: true,
			conn: func(f *fakeBrowser, p *fakePlaylists) source.Connection {
				return source.Connection{Browser: f, Lists: p}
			},
		},
		{
			name: "artists and playlists", artists: true, playlists: true,
			conn: func(f *fakeBrowser, p *fakePlaylists) source.Connection {
				return source.Connection{Browser: f, Artists: f, Lists: p}
			},
		},
		{
			name: "tracks and playlists", tracks: true, playlists: true,
			conn: func(f *fakeBrowser, p *fakePlaylists) source.Connection {
				return source.Connection{Browser: f, Tracks: f, Lists: p}
			},
		},
		{
			name: "every listing", artists: true, tracks: true, playlists: true,
			conn: func(f *fakeBrowser, p *fakePlaylists) source.Connection {
				return source.Connection{Browser: f, Artists: f, Tracks: f, Lists: p}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next, lists := newFakeBrowser(), newFakePlaylists()
			cached := Wrap(new(tt.conn(next, lists)), DefaultTTL, DefaultRows)

			assert.Equal(t, tt.artists, cached.Artists != nil, "lists artists")
			assert.Equal(t, tt.tracks, cached.Tracks != nil, "lists tracks")
			assert.Equal(t, tt.playlists, cached.Lists != nil, "lists playlists")
			assert.NotNil(t, cached.Refresh, "refreshes")

			askAll(t, cached, albumsReq("", 0, 10), albumsReq("", 0, 10))
			assert.Equal(t, 1, next.count(albumsReq("", 0, 10)))

			if tt.playlists {
				for range 2 {
					query := catalog.PlaylistQuery{Offset: 0, Limit: 10, Sort: catalog.PlaylistSourceOrder}

					_, err := cached.Lists.Playlists(t.Context(), query)
					require.NoError(t, err)
				}

				assert.Equal(t, 1, lists.count(playlistsReq(0, 10, catalog.PlaylistSourceOrder)))
			}
		})
	}
}

// TestWrapPlaylistHitsAndRefresh covers the cache asking once for each page of playlists in each
// order and for each playlist's tracks, and answering repeats itself.
//
// A playlist's tracks are never returned for an album with the same Ref. Refresh drops the playlist
// answers, and failures are never kept.
func TestWrapPlaylistHitsAndRefresh(t *testing.T) {
	t.Parallel()

	next, lists := newFakeBrowser(), newFakePlaylists()
	cached := Wrap(&source.Connection{Browser: next, Lists: lists}, DefaultTTL, DefaultRows)
	lister := cached.Lists

	first := catalog.PlaylistQuery{Offset: 0, Limit: 2, Sort: catalog.PlaylistSourceOrder}
	second := catalog.PlaylistQuery{Offset: 2, Limit: 2, Sort: catalog.PlaylistSourceOrder}

	page, err := lister.Playlists(t.Context(), first)
	require.NoError(t, err)
	assert.Equal(t, fakeTotal, page.Total)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "pl-0", page.Items[0].Ref)
	assert.Equal(t, 1, page.Skipped)

	page.Items[0].Title = "scribbled"

	again, err := lister.Playlists(t.Context(), first)
	require.NoError(t, err)
	assert.Equal(t, "Playlist 0", again.Items[0].Title, "the cache keeps its own copy")

	_, err = lister.Playlists(t.Context(), second)
	require.NoError(t, err)
	assert.Equal(t, 1, lists.count(playlistsReq(0, 2, catalog.PlaylistSourceOrder)))
	assert.Equal(t, 1, lists.count(playlistsReq(2, 2, catalog.PlaylistSourceOrder)))

	_, err = lister.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 2, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, 1, lists.count(playlistsReq(0, 2, catalog.PlaylistName)), "another order asks again")

	reversed := playlistsReq(0, 2, catalog.PlaylistName)
	reversed.playlists.Reversed = true

	for range 2 {
		_, err = lister.Playlists(t.Context(), catalog.PlaylistQuery{
			Offset: 0, Limit: 2, Sort: catalog.PlaylistName, Reversed: true,
		})
		require.NoError(t, err)
	}

	assert.Equal(t, 1, lists.count(reversed), "the order run the other way is asked for once")

	for range 2 {
		tracks, tracksErr := lister.PlaylistTracks(t.Context(), "pl-1")
		require.NoError(t, tracksErr)
		assert.Len(t, tracks, 2)
	}

	assert.Equal(t, 1, lists.count(playlistTracksReq("pl-1")))

	albumTracks, err := cached.Browser.AlbumTracks(t.Context(), "pl-1")
	require.NoError(t, err)
	assert.Equal(t, answerTo(tracksReq("pl-1")).tracks, albumTracks, "an album's tracks are not a playlist's")

	cached.Refresh()

	_, err = lister.Playlists(t.Context(), first)
	require.NoError(t, err)
	_, err = lister.PlaylistTracks(t.Context(), "pl-1")
	require.NoError(t, err)
	assert.Equal(t, 2, lists.count(playlistsReq(0, 2, catalog.PlaylistSourceOrder)), "Refresh drops the playlist pages")
	assert.Equal(t, 2, lists.count(playlistTracksReq("pl-1")), "Refresh drops the playlist tracks")

	lists.mu.Lock()
	lists.fail = errDown
	lists.mu.Unlock()

	for range 2 {
		_, err = lister.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 4, Limit: 2, Sort: catalog.PlaylistSourceOrder})
		require.ErrorIs(t, err, errDown)

		_, err = lister.PlaylistTracks(t.Context(), "pl-9")
		require.ErrorIs(t, err, errDown)
	}

	assert.Equal(t, 2, lists.count(playlistsReq(4, 2, catalog.PlaylistSourceOrder)), "failures are not kept")
	assert.Equal(t, 2, lists.count(playlistTracksReq("pl-9")), "failures are not kept")
}
