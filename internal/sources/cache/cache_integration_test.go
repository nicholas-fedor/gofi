// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache_test

import (
	"context"
	"maps"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/cache"
)

// server is a live source behind the cache. Its answers follow from each request alone, as
// [pageOf] and [tracksOf] give them, so a test can tell what any call should return. It counts
// the calls for each request, keyed by the [sources.AlbumQuery] of a page or the [albumKey] of
// an album's tracks.
type server struct {
	// calls counts the calls by request.
	calls map[any]int
	// mu guards calls.
	mu sync.Mutex
}

// albumKey is the key the server counts calls for an album's tracks under.
type albumKey string

// call is one request a test makes of a browser, with the server's answer to it.
type call struct {
	// key is the request, as the server counts it.
	key any
	// want is the server's answer.
	want any
	// run makes the call on b.
	run func(ctx context.Context, b sources.Browser) (any, error)
}

// listingSize is how many albums the server lists.
const listingSize = 500

var _ sources.Browser = (*server)(nil)

// newServer returns a server that has seen no calls.
//
// Returns:
//   - *server: the server.
func newServer() *server {
	return &server{calls: map[any]int{}, mu: sync.Mutex{}}
}

// AlbumTracks counts the call and returns the tracks [tracksOf] gives.
//
// Parameters:
//   - _: unused.
//   - album: the Ref of the album.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: always nil.
func (s *server) AlbumTracks(_ context.Context, album string) ([]sources.Track, error) {
	s.called(albumKey(album))

	return tracksOf(album), nil
}

// Albums counts the call and returns the page [pageOf] gives.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - sources.Page[sources.Album]: the page.
//   - error: always nil.
func (s *server) Albums(_ context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	s.called(q)

	return pageOf(q), nil
}

// counts returns how many calls asked for each request.
//
// Returns:
//   - map[any]int: the number of calls by request.
func (s *server) counts() map[any]int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return maps.Clone(s.calls)
}

// called records a call for the request key.
//
// Parameters:
//   - key: the request.
func (s *server) called(key any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls[key]++
}

// pageOf returns the page q asks for of the server's listing, numbered from q.Offset, so a page
// at or past the end is empty.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - sources.Page[sources.Album]: the page.
func pageOf(q sources.AlbumQuery) sources.Page[sources.Album] {
	end := min(q.Offset+q.Limit, listingSize)
	items := make([]sources.Album, 0, max(end-q.Offset, 0))

	for n := q.Offset; n < end; n++ {
		items = append(items, sources.Album{
			Source: "srv", Ref: q.Artist + "/" + strconv.Itoa(n), Title: "Album " + strconv.Itoa(n),
			Artist: q.Artist, Year: 2000 + n%25, Tracks: 10, Duration: 40 * time.Minute,
		})
	}

	return sources.Page[sources.Album]{Items: items, Total: listingSize}
}

// tracksOf returns the server's two tracks of album.
//
// Parameters:
//   - album: the Ref of the album.
//
// Returns:
//   - []sources.Track: the tracks.
func tracksOf(album string) []sources.Track {
	return []sources.Track{
		{Source: "srv", Ref: album + "/1", Title: "One", Artist: "Band", Album: album, Year: 2000, Duration: time.Minute},
		{Source: "srv", Ref: album + "/2", Title: "Two", Artist: "Band", Album: album, Year: 2000, Duration: time.Minute},
	}
}

// albumsCall returns the call for a page of albums.
//
// Parameters:
//   - artist: the artist Ref, or "" for every album.
//   - offset: how many albums come before the page.
//   - limit: the most albums the page holds.
//
// Returns:
//   - call: the call.
func albumsCall(artist string, offset, limit int) call {
	q := sources.AlbumQuery{Artist: artist, Offset: offset, Limit: limit}
	run := func(ctx context.Context, b sources.Browser) (any, error) { return b.Albums(ctx, q) }

	return call{key: q, want: pageOf(q), run: run}
}

// tracksCall returns the call for the tracks of album.
//
// Parameters:
//   - album: the Ref of the album.
//
// Returns:
//   - call: the call.
func tracksCall(album string) call {
	run := func(ctx context.Context, b sources.Browser) (any, error) { return b.AlbumTracks(ctx, album) }

	return call{key: albumKey(album), want: tracksOf(album), run: run}
}

// runAll makes each call on b in turn and checks that every one gets the server's answer.
//
// Parameters:
//   - t: the test.
//   - b: the browser to call.
//   - calls: the calls.
func runAll(t *testing.T, b sources.Browser, calls ...call) {
	t.Helper()

	for _, c := range calls {
		got, err := c.run(t.Context(), b)
		require.NoError(t, err)
		assert.Equal(t, c.want, got, "answer to %v", c.key)
	}
}

// scribble changes every album or track in got, as a careless caller might.
//
// Parameters:
//   - got: the answer to change, a page of albums or a list of tracks.
func scribble(got any) {
	switch answer := got.(type) {
	case sources.Page[sources.Album]:
		for i := range answer.Items {
			answer.Items[i].Title = "scribbled"
		}
	case []sources.Track:
		for i := range answer {
			answer[i].Title = "scribbled"
		}
	default:
		// A browser returns nothing else.
	}
}

// TestBrowserHitsAndMisses covers the cache asking the server once per request and answering
// repeats itself with the same answer. Pages differ by artist, offset and limit, an empty page
// past the end is kept like any other, and a page never stands in for the tracks of an album
// that shares its ref.
func TestBrowserHitsAndMisses(t *testing.T) {
	t.Parallel()

	// all is the first page of every album.
	all := albumsCall("", 0, 100)

	// tests lists the calls each case makes in order.
	tests := []struct {
		// name names the case.
		name string
		// calls are the calls made in order.
		calls []call
	}{
		{name: "a repeated page is asked for once", calls: []call{all, all, all}},
		{name: "pages at other offsets are apart", calls: []call{all, albumsCall("", 100, 100), all, albumsCall("", 100, 100)}},
		{name: "pages with other limits are apart", calls: []call{all, albumsCall("", 0, 50), all, albumsCall("", 0, 50)}},
		{
			name:  "an artist's albums are apart from every album",
			calls: []call{all, albumsCall("ar-1", 0, 100), albumsCall("ar-2", 0, 100), albumsCall("ar-1", 0, 100)},
		},
		{name: "a page past the end is kept", calls: []call{albumsCall("", listingSize, 100), albumsCall("", listingSize, 100)}},
		{name: "album tracks are kept by album", calls: []call{tracksCall("al-1"), tracksCall("al-2"), tracksCall("al-1")}},
		{
			name:  "a page and an album's tracks with one ref stay apart",
			calls: []call{albumsCall("x", 0, 0), tracksCall("x"), albumsCall("x", 0, 0), tracksCall("x")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := newServer()
			cached := cache.New(srv, cache.DefaultTTL, cache.DefaultSize)

			runAll(t, cached, tt.calls...)

			want := map[any]int{}
			for _, c := range tt.calls {
				want[c.key] = 1
			}

			assert.Equal(t, want, srv.counts())
		})
	}
}

// TestBrowserTTL covers a kept answer staying fresh until its time to live has passed since the
// server returned it, then being asked for again and kept afresh. A hit does not extend the time
// to live. The clock is the fake one of a synctest bubble.
func TestBrowserTTL(t *testing.T) {
	t.Parallel()

	// ttl is the time to live of every case's cache.
	const ttl = cache.DefaultTTL

	// tests lists the pauses between calls in each case.
	tests := []struct {
		// name names the case.
		name string
		// waits are the pauses before each round of calls after the first.
		waits []time.Duration
		// want is how many times the server is asked for each request in all.
		want int
	}{
		{name: "fresh until just before the ttl", waits: []time.Duration{ttl - time.Nanosecond}, want: 1},
		{name: "stale once the ttl has passed", waits: []time.Duration{ttl}, want: 2},
		{name: "stale long after", waits: []time.Duration{3 * ttl}, want: 2},
		{name: "a hit does not extend the ttl", waits: []time.Duration{ttl / 2, ttl / 2}, want: 2},
		{name: "a refetched answer is fresh for another ttl", waits: []time.Duration{ttl, ttl - time.Nanosecond}, want: 2},
		{name: "each ttl asks again", waits: []time.Duration{ttl, ttl, ttl}, want: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				srv := newServer()
				cached := cache.New(srv, ttl, cache.DefaultSize)
				calls := []call{albumsCall("", 0, 100), tracksCall("al-1")}

				runAll(t, cached, calls...)

				for _, wait := range tt.waits {
					time.Sleep(wait)
					runAll(t, cached, calls...)
				}

				for _, c := range calls {
					assert.Equal(t, tt.want, srv.counts()[c.key], "calls for %v", c.key)
				}
			})
		})
	}
}

// TestBrowserRefresh covers Refresh dropping every kept answer, so the next call for each goes
// to the server again and is kept afresh, however many times Refresh runs in a row.
func TestBrowserRefresh(t *testing.T) {
	t.Parallel()

	// tests lists how many times each case refreshes.
	tests := []struct {
		// name names the case.
		name string
		// refreshes is how many times Refresh runs between the calls.
		refreshes int
		// want is how many times the server is asked for each request in all.
		want int
	}{
		{name: "without a refresh every answer stays", refreshes: 0, want: 1},
		{name: "a refresh drops every answer", refreshes: 1, want: 2},
		{name: "refreshes in a row drop each answer once", refreshes: 3, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := newServer()
			cached := cache.New(srv, cache.DefaultTTL, cache.DefaultSize)
			calls := []call{albumsCall("", 0, 100), albumsCall("", 100, 100), tracksCall("al-1")}

			runAll(t, cached, calls...)

			for range tt.refreshes {
				cached.Refresh()
			}

			runAll(t, cached, calls...)
			runAll(t, cached, calls...)

			for _, c := range calls {
				assert.Equal(t, tt.want, srv.counts()[c.key], "calls for %v", c.key)
			}
		})
	}
}

// TestBrowserCopies covers the cache copying answers in and out. Changing what a call returned,
// on the miss or on a hit, does not change what later calls get.
func TestBrowserCopies(t *testing.T) {
	t.Parallel()

	// tests lists the call each case makes.
	tests := []struct {
		// name names the case.
		name string
		// call is the call made.
		call call
	}{
		{name: "albums", call: albumsCall("", 0, 3)},
		{name: "album tracks", call: tracksCall("al-1")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := newServer()
			cached := cache.New(srv, cache.DefaultTTL, cache.DefaultSize)

			for i := range 3 {
				got, err := tt.call.run(t.Context(), cached)
				require.NoError(t, err)
				require.Equal(t, tt.call.want, got, "answer to call %d", i)

				scribble(got)
			}

			assert.Equal(t, 1, srv.counts()[tt.call.key])
		})
	}
}
