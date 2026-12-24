// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"errors"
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

// TestNew covers a new cache taking its time to live and its limit of rows as they are passed.
//
// A time to live of zero or less keeps nothing, and so does a limit below one. Then the cache
// passes each call to the browser behind it.
func TestNew(t *testing.T) {
	t.Parallel()

	// tests lists the settings each case passes to New.
	tests := []struct {
		// name names the case.
		name string
		// ttl is the time to live passed to New.
		ttl time.Duration
		// rows is the most rows passed to New.
		rows int
		// want is how many times next is asked for each of two requests asked for three times.
		want int
	}{
		{name: "the defaults keep answers", ttl: DefaultTTL, rows: DefaultRows, want: 1},
		{name: "zero rows keep nothing", ttl: time.Minute, rows: 0, want: 3},
		{name: "negative rows keep nothing", ttl: time.Minute, rows: -1, want: 3},
		{name: "a zero ttl keeps nothing", ttl: 0, rows: 16, want: 3},
		{name: "a negative ttl keeps nothing", ttl: -time.Minute, rows: 16, want: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := newBrowser(next, tt.ttl, tt.rows)

			assert.Same(t, next, cached.next)
			assert.Equal(t, tt.ttl, cached.ttl)
			assert.Equal(t, tt.rows, cached.rows)

			page, tracks := albumsReq("", 0, 100), tracksReq("al-1")
			askAll(t, browsing(cached), page, tracks, page, tracks, page, tracks)

			assert.Equal(t, map[request]int{page: tt.want, tracks: tt.want}, next.counts())
			assertBounded(t, cached)
		})
	}
}

// TestBrowserEvicts covers the cache keeping at most its rows by dropping the least recently used
// answers. A hit and a fetch both count as a use, and albums and tracks share the room. An answer
// larger than the whole cache is not kept.
func TestBrowserEvicts(t *testing.T) {
	t.Parallel()

	// step is one ask, and whether the cache answers it without asking next.
	type step struct {
		// req is the request.
		req request
		// hit is whether the cache answers it itself.
		hit bool
	}

	// Each album page has one row, and the album's tracks have two.
	first, second, tracks := albumsReq("", 0, 1), albumsReq("", 1, 1), tracksReq("al-1")
	large := albumsReq("", 0, 100)

	// tests lists the asks of each case in order.
	tests := []struct {
		// name names the case.
		name string
		// steps are the asks in order.
		steps []step
		// rows is the most rows the cache keeps.
		rows int
	}{
		{
			name: "the least recently used answer goes first",
			rows: 3,
			steps: []step{
				{first, false},
				{second, false},
				{first, true},
				{tracks, false}, // The second page goes.
				{first, true},
				{tracks, true},
				{second, false}, // The first page goes.
				{first, false},  // The tracks go.
				{second, true},
			},
		},
		{
			name: "room for the largest answer keeps the last answer only",
			rows: 2,
			steps: []step{
				{first, false}, {first, true}, {tracks, false}, {tracks, true}, {first, false}, {tracks, false},
			},
		},
		{
			name:  "an answer larger than the cache is not kept",
			rows:  2,
			steps: []step{{large, false}, {large, false}, {first, false}, {first, true}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := newBrowser(next, time.Minute, tt.rows)

			for i, s := range tt.steps {
				want := next.count(s.req)
				if !s.hit {
					want++
				}

				askAll(t, browsing(cached), s.req)
				assert.Equal(t, want, next.count(s.req), "calls after step %d", i)
				assertBounded(t, cached)
			}
		})
	}
}

// TestBrowserKeysShelves covers one genre's albums, one decade's albums, and every album in the
// order run the other way. Each has an answer of its own beside every album's. A listing never
// takes the answer of another.
func TestBrowserKeysShelves(t *testing.T) {
	t.Parallel()

	next := newFakeBrowser()
	cached := newBrowser(next, time.Minute, DefaultRows)

	every := albumsReq("", 0, 100)
	genre, decade, reversed := every, every, every
	genre.albums.Genre, decade.albums.Decade, reversed.albums.Reversed = "Trip hop", 1990, true

	for _, req := range []request{every, genre, decade, reversed, every, genre, decade, reversed} {
		askAll(t, browsing(cached), req)
	}

	assert.Equal(t, 1, next.count(every))
	assert.Equal(t, 1, next.count(reversed), "the order run the other way is asked for once")
	assert.Equal(t, 1, next.count(genre), "the genre's albums are asked for once")
	assert.Equal(t, 1, next.count(decade), "the decade's albums are asked for once")
}

// TestBrowserKeysTrackOrders covers a page of tracks in another order, and in the same order run
// the other way, each with an answer of its own. A listing never takes the answer of another.
func TestBrowserKeysTrackOrders(t *testing.T) {
	t.Parallel()

	next := newFakeBrowser()
	cached := newBrowser(next, time.Minute, DefaultRows)
	cached.tracks = next
	listed := source.Connection{Browser: cached, Artists: nil, Tracks: cached}

	byArtist := trackPageReq(0, 50)
	byTitle, reversed := byArtist, byArtist
	byTitle.tracks.Sort, reversed.tracks.Reversed = catalog.TrackTitle, true

	for _, req := range []request{byArtist, byTitle, reversed, byArtist, byTitle, reversed} {
		_, err := ask(t.Context(), listed, req)
		require.NoError(t, err)
	}

	assert.Equal(t, 1, next.count(byArtist))
	assert.Equal(t, 1, next.count(byTitle), "another order is asked for once")
	assert.Equal(t, 1, next.count(reversed), "the order run the other way is asked for once")
}

// TestBrowserKeysArtistOrders covers a page of artists in another order, and in the same order run
// the other way, which each keep an answer of their own.
func TestBrowserKeysArtistOrders(t *testing.T) {
	t.Parallel()

	next := newFakeBrowser()
	cached := newBrowser(next, time.Minute, DefaultRows)
	cached.artists = next
	listed := source.Connection{Browser: cached, Artists: cached, Tracks: nil}

	byName := artistsReq(0, 50)
	byAlbums, reversed := byName, byName
	byAlbums.artists.Sort, reversed.artists.Reversed = catalog.ArtistAlbums, true

	for _, req := range []request{byName, byAlbums, reversed, byName, byAlbums, reversed} {
		_, err := ask(t.Context(), listed, req)
		require.NoError(t, err)
	}

	assert.Equal(t, 1, next.count(byName))
	assert.Equal(t, 1, next.count(byAlbums), "another order is asked for once")
	assert.Equal(t, 1, next.count(reversed), "the order run the other way is asked for once")
}

// TestBrowserDoesNotKeepFailures covers an error from next reaching the caller unchanged. It also
// covers a canceled call returning the answer as the browser behind the cache gave it. Neither is
// kept, and the next ask goes to next again, whose answer is kept.
func TestBrowserDoesNotKeepFailures(t *testing.T) {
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
		{name: "a canceled call's error is not kept", fail: context.Canceled, cancel: true},
		{name: "a canceled call's answer is not kept", fail: nil, cancel: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next := newFakeBrowser()
			cached := newBrowser(next, time.Minute, DefaultRows)
			page, tracks := albumsReq("", 0, 100), tracksReq("al-1")

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if tt.cancel {
				cancel()
			}

			next.failWith(tt.fail)

			for _, req := range []request{page, tracks} {
				got, err := ask(ctx, browsing(cached), req)
				if tt.fail == nil {
					require.NoError(t, err)
					assert.Equal(t, answerTo(req), got)

					continue
				}

				require.ErrorIs(t, err, tt.fail)
				require.EqualError(t, err, tt.fail.Error())
				assert.Zero(t, got)
			}

			next.failWith(nil)
			askAll(t, browsing(cached), page, tracks, page, tracks)

			assert.Equal(t, map[request]int{page: 2, tracks: 2}, next.counts())
			assertBounded(t, cached)
		})
	}
}

// TestBrowserInFlight covers calls still waiting on next.
//
// The cache's lock is free while they wait. Calls for one request that wait together keep one
// answer once next returns. An answer that waited across a Refresh or a cancel goes back to its
// caller without being kept.
func TestBrowserInFlight(t *testing.T) {
	t.Parallel()

	// tests lists what happens while each case's calls wait on next.
	tests := []struct {
		// during runs while the calls wait.
		during func(b *browser, cancel context.CancelFunc)
		// name names the case.
		name string
		// callers is how many calls for each request wait on next together.
		callers int
		// want is how many times next is asked for each request once two more asks follow.
		want int
	}{
		{
			name: "an answer is kept once next returns", callers: 1, want: 1,
			during: func(*browser, context.CancelFunc) {},
		},
		{
			name: "calls that wait together keep one answer", callers: 3, want: 3,
			during: func(*browser, context.CancelFunc) {},
		},
		{
			name: "an answer that waited across a Refresh is not kept", callers: 1, want: 2,
			during: func(b *browser, _ context.CancelFunc) { b.refresh() },
		},
		{
			name: "an answer that waited across a cancel is not kept", callers: 1, want: 2,
			during: func(_ *browser, cancel context.CancelFunc) { cancel() },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				next := newFakeBrowser()
				cached := newBrowser(next, time.Minute, DefaultRows)
				hold := next.holdCalls()
				reqs := []request{albumsReq("", 0, 100), tracksReq("al-1")}
				results := make(chan result)

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				for range tt.callers {
					for _, req := range reqs {
						go func() {
							got, err := ask(ctx, browsing(cached), req)
							results <- result{err: err, got: got, req: req}
						}()

						// Each call starts once the ones before it wait on next. A cache that is still
						// locked while they wait fails here at once.
						synctest.Wait()
						require.True(t, cached.mu.TryLock(), "lock held while next works for %+v", req)
						cached.mu.Unlock()
					}
				}

				for _, req := range reqs {
					require.Equal(t, tt.callers, next.count(req), "calls waiting for %+v", req)
				}

				tt.during(cached, cancel)
				close(hold)

				for range tt.callers * len(reqs) {
					res := <-results
					require.NoError(t, res.err)
					assert.Equal(t, answerTo(res.req), res.got)
				}

				for _, req := range reqs {
					askAll(t, browsing(cached), req, req)
					assert.Equal(t, tt.want, next.count(req), "calls for %+v", req)
				}

				assertBounded(t, cached)
			})
		})
	}
}

// TestAnswerClone covers clone keeping nil and empty slices as they are, and sharing no slice with
// the original.
func TestAnswerClone(t *testing.T) {
	t.Parallel()

	// tests lists the answers each case clones.
	tests := []struct {
		// in builds the answer to clone, afresh for each call.
		in func() answer
		// name names the case.
		name string
	}{
		{
			name: "nil slices stay nil",
			in: func() answer {
				return answer{albums: catalog.Page[catalog.Album]{Items: nil, Total: catalog.TotalUnknown}, tracks: nil}
			},
		},
		{
			name: "empty slices stay empty",
			in: func() answer {
				return answer{albums: catalog.Page[catalog.Album]{Items: []catalog.Album{}, Total: 0}, tracks: []catalog.Track{}}
			},
		},
		{
			name: "albums and tracks are copied",
			in: func() answer {
				return answer{albums: answerTo(albumsReq("", 0, 3)).albums, tracks: answerTo(tracksReq("al-1")).tracks}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			orig := tt.in()
			got := orig.clone()

			assert.Equal(t, tt.in(), got)

			scribble(&got)

			assert.Equal(t, tt.in(), orig)
		})
	}
}

// TestBrowserConcurrent drives one small cache and its listings from many goroutines at once.
//
// Refresh runs mixed in, and every caller changes what it gets back. The race detector then checks
// the locking and the copies. Every answer must be right, and the cache must stay within its rows.
func TestBrowserConcurrent(t *testing.T) {
	t.Parallel()

	const (
		// workers is how many goroutines ask at once.
		workers = 16
		// asks is how many asks each goroutine makes.
		asks = 400
		// rows is the most rows the cache keeps. The hot answers' 22 rows fit in it, and the cold
		// ones push answers out.
		rows = 30
		// refreshEvery is how many asks of the first goroutine come between refreshes.
		refreshEvery = 50
	)

	// hot requests are asked for most, so most of their asks are hits.
	hot := []request{albumsReq("", 0, 5), albumsReq("", 5, 5), tracksReq("al-0"), artistsReq(0, 5), trackPageReq(0, 5)}

	// cold requests are asked for now and then, so they push answers out.
	cold := make([]request, 0, 24)
	for i := range 12 {
		cold = append(cold, albumsReq("ar-"+strconv.Itoa(i%3), 10*i, 5), tracksReq("al-cold-"+strconv.Itoa(i)))
	}

	next := newFakeBrowser()
	cached := newBrowser(next, time.Minute, rows)
	cached.artists, cached.tracks = next, next
	listed := source.Connection{Browser: cached, Artists: cached, Tracks: cached}

	// errs holds each goroutine's failure, checked once they are all done.
	errs := make([]error, workers)

	var wg sync.WaitGroup

	for w := range workers {
		wg.Go(func() {
			for i := range asks {
				if w == 0 && i%refreshEvery == 0 {
					cached.refresh()
				}

				req := hot[(w+i)%len(hot)]
				if i%4 == 3 {
					req = cold[(w*7+i)%len(cold)]
				}

				got, err := ask(t.Context(), listed, req)
				if err != nil {
					errs[w] = err

					return
				}

				if !assert.Equal(t, answerTo(req), got, "answer to %+v", req) {
					return
				}

				scribble(&got)
			}
		})
	}

	wg.Wait()

	require.NoError(t, errors.Join(errs...))
	assertBounded(t, cached)
	assert.Equal(t, uint64(asks/refreshEvery), cached.generation)
	assert.Less(t, next.total(), workers*asks, "some asks should be hits")
}
