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

	"github.com/nicholas-fedor/gofi/internal/accounts/cache"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// server is a live source behind the cache. Its answers follow from each request alone, which
// lets a test tell what any call should return. A page has the albums at its offset and limit in
// a listing of 500, and an album has two tracks. The server counts the calls for each request,
// keyed by the [catalog.AlbumQuery] of a page or by the album's Ref for an album's tracks.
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
	run func(ctx context.Context, b source.Browser) (any, error)
}

// listingSize is how many albums the server lists.
const listingSize = 500

var _ source.Browser = (*server)(nil)

// newServer returns a server that has seen no calls.
//
// Returns:
//   - *server: the server.
func newServer() *server {
	return &server{calls: map[any]int{}, mu: sync.Mutex{}}
}

// AlbumTracks counts the call and returns the album's two tracks.
//
// Parameters:
//   - _: unused.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: always nil.
func (s *server) AlbumTracks(_ context.Context, album string) ([]catalog.Track, error) {
	s.called(albumKey(album))

	return tracksOf(album), nil
}

// Albums counts the call and returns the queried page of the listing of 500 albums.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: always nil.
func (s *server) Albums(_ context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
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

// pageOf returns the queried page of the server's listing, with its albums numbered from the
// query's offset. A page at or past the end is empty. Each order other than the default titles
// its albums after it.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
func pageOf(q catalog.AlbumQuery) catalog.Page[catalog.Album] {
	end := min(q.Offset+q.Limit, listingSize)
	items := make([]catalog.Album, 0, max(end-q.Offset, 0))

	order := ""
	if q.Sort != catalog.SortAdded {
		order = " by " + q.Sort.String()
	}

	for n := q.Offset; n < end; n++ {
		items = append(items, catalog.Album{
			Source: "srv", Ref: q.Artist + "/" + strconv.Itoa(n), Title: "Album " + strconv.Itoa(n) + order,
			Artist: q.Artist, Year: 2000 + n%25, Tracks: 10, Duration: 40 * time.Minute,
		})
	}

	return catalog.Page[catalog.Album]{Items: items, Total: listingSize}
}

// tracksOf returns the server's two tracks of album.
//
// Parameters:
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
func tracksOf(album string) []catalog.Track {
	return []catalog.Track{
		{Source: "srv", Ref: album + "/1", Title: "One", Artist: "Band", Album: album, Year: 2000, Duration: time.Minute},
		{Source: "srv", Ref: album + "/2", Title: "Two", Artist: "Band", Album: album, Year: 2000, Duration: time.Minute},
	}
}

// albumsCall returns the call for a page of albums.
//
// Parameters:
//   - artist: the artist Ref, or "" for every album.
//   - offset: how many albums come before the page.
//   - limit: the most albums on the page.
//   - sort: the order of the listing.
//
// Returns:
//   - call: the call.
func albumsCall(artist string, offset, limit int, sort catalog.AlbumSort) call {
	q := catalog.AlbumQuery{Artist: artist, Offset: offset, Limit: limit, Sort: sort}
	run := func(ctx context.Context, b source.Browser) (any, error) { return b.Albums(ctx, q) }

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
	run := func(ctx context.Context, b source.Browser) (any, error) { return b.AlbumTracks(ctx, album) }

	return call{key: albumKey(album), want: tracksOf(album), run: run}
}

// runAll makes the calls on a browser one after another and checks that each gets the server's
// answer.
//
// Parameters:
//   - t: the test.
//   - b: the browser to call.
//   - calls: the calls.
func runAll(t *testing.T, b source.Browser, calls ...call) {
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
	case catalog.Page[catalog.Album]:
		for i := range answer.Items {
			answer.Items[i].Title = "scribbled"
		}
	case []catalog.Track:
		for i := range answer {
			answer[i].Title = "scribbled"
		}
	default:
		// A browser returns nothing else.
	}
}

// TestBrowserHitsAndMisses covers the cache asking the server once per request and answering
// repeats itself with the same answer. Pages differ by artist, offset, limit and order, so two
// orders never share an answer. An empty page past the end is kept like any other. A page is
// never returned for the tracks of an album that shares its ref.
func TestBrowserHitsAndMisses(t *testing.T) {
	t.Parallel()

	// page returns the call for a page of the most recently added albums, and all is the first.
	page := func(artist string, offset, limit int) call {
		return albumsCall(artist, offset, limit, catalog.SortAdded)
	}
	all := page("", 0, 100)
	byName, random := albumsCall("", 0, 100, catalog.SortName), albumsCall("", 0, 100, catalog.SortRandom)

	// tests lists the calls each case makes in order.
	tests := []struct {
		// name names the case.
		name string
		// calls are the calls made in order.
		calls []call
	}{
		{name: "a repeated page is asked for once", calls: []call{all, all, all}},
		{name: "pages at other offsets are apart", calls: []call{all, page("", 100, 100), all, page("", 100, 100)}},
		{name: "pages with other limits are apart", calls: []call{all, page("", 0, 50), all, page("", 0, 50)}},
		{name: "pages in other orders are apart", calls: []call{all, byName, random, all, byName, random}},
		{
			name:  "an artist's albums are apart from every album",
			calls: []call{all, page("ar-1", 0, 100), page("ar-2", 0, 100), page("ar-1", 0, 100)},
		},
		{name: "a page past the end is kept", calls: []call{page("", listingSize, 100), page("", listingSize, 100)}},
		{name: "album tracks are kept by album", calls: []call{tracksCall("al-1"), tracksCall("al-2"), tracksCall("al-1")}},
		{
			name:  "a page and an album's tracks with one ref stay apart",
			calls: []call{page("x", 0, 0), tracksCall("x"), page("x", 0, 0), tracksCall("x")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := newServer()
			cached := cache.Wrap(&source.Connection{Browser: srv}, cache.DefaultTTL, cache.DefaultRows)

			runAll(t, cached.Browser, tt.calls...)

			want := map[any]int{}
			for _, c := range tt.calls {
				want[c.key] = 1
			}

			assert.Equal(t, want, srv.counts())
		})
	}
}

// TestBrowserTTL covers the cache returning a kept answer until its time to live has passed since
// the server returned it. Then it is asked for again and kept afresh. A hit does not extend the
// time to live. The clock is the fake one of a synctest bubble.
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
				cached := cache.Wrap(&source.Connection{Browser: srv}, ttl, cache.DefaultRows)
				calls := []call{albumsCall("", 0, 100, catalog.SortAdded), tracksCall("al-1")}

				runAll(t, cached.Browser, calls...)

				for _, wait := range tt.waits {
					time.Sleep(wait)
					runAll(t, cached.Browser, calls...)
				}

				for _, c := range calls {
					assert.Equal(t, tt.want, srv.counts()[c.key], "calls for %v", c.key)
				}
			})
		})
	}
}

// TestBrowserRefresh covers Refresh dropping every kept answer, whether it runs once or several
// times in a row. The next call for each request goes to the server again and is kept afresh.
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
			cached := cache.Wrap(&source.Connection{Browser: srv}, cache.DefaultTTL, cache.DefaultRows)
			calls := []call{albumsCall("", 0, 100, catalog.SortAdded), albumsCall("", 100, 100, catalog.SortAdded), tracksCall("al-1")}

			runAll(t, cached.Browser, calls...)

			for range tt.refreshes {
				cached.Refresh()
			}

			runAll(t, cached.Browser, calls...)
			runAll(t, cached.Browser, calls...)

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
		{name: "albums", call: albumsCall("", 0, 3, catalog.SortAdded)},
		{name: "album tracks", call: tracksCall("al-1")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := newServer()
			cached := cache.Wrap(&source.Connection{Browser: srv}, cache.DefaultTTL, cache.DefaultRows)

			for i := range 3 {
				got, err := tt.call.run(t.Context(), cached.Browser)
				require.NoError(t, err)
				require.Equal(t, tt.call.want, got, "answer to call %d", i)

				scribble(got)
			}

			assert.Equal(t, 1, srv.counts()[tt.call.key])
		})
	}
}
