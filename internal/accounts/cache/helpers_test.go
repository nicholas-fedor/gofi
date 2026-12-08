// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeBrowser is a [source.Browser] that also lists its artists and tracks. Its answers follow
// from each request alone, which lets a test tell what any call should return. A page has the
// entries at its offset and limit out of 1,000, and an album has two tracks. The fake counts the
// calls for each request. It can fail every call, or block every call until the test releases
// it. It ignores its context, like a source that finishes an answer after a cancel, which shows
// tests what the cache does with such an answer.
type fakeBrowser struct {
	// calls counts the calls by request.
	calls map[request]int
	// fail, when set, is returned by every call.
	fail error
	// hold, when set, blocks every call until it is closed.
	hold chan struct{}
	// mu guards calls, fail and hold.
	mu sync.Mutex
}

// result is what one call made on another goroutine returned.
type result struct {
	// err is the call's failure.
	err error
	// got is the call's answer.
	got answer
	// req is the request.
	req request
}

// fakeTotal is how many entries each of the fake browser's listings holds.
const fakeTotal = 1000

var (
	// errDown is the failure the fake browser returns while its server is down.
	errDown = errors.New("server down")
	// errNoListing is the failure a test's call returns for a listing the connection lacks.
	errNoListing = errors.New("browser has no such listing")
)

var _ source.Browser = (*fakeBrowser)(nil)

// newFakeBrowser returns a fake browser that answers every call at once.
//
// Returns:
//   - *fakeBrowser: the fake.
func newFakeBrowser() *fakeBrowser {
	return &fakeBrowser{calls: map[request]int{}, fail: nil, hold: nil, mu: sync.Mutex{}}
}

// AlbumTracks counts the call and returns the album's two tracks.
//
// Parameters:
//   - _: unused.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the injected failure.
func (f *fakeBrowser) AlbumTracks(_ context.Context, album string) ([]catalog.Track, error) {
	req := tracksReq(album)

	err := f.called(req)
	if err != nil {
		return nil, err
	}

	return answerTo(req).tracks, nil
}

// Albums counts the call and returns the queried page, out of 1,000 albums.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: the injected failure.
func (f *fakeBrowser) Albums(_ context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	req := request{
		ref: q.Artist, genre: q.Genre, decade: q.Decade, offset: q.Offset, limit: q.Limit, sort: q.Sort, kind: kindAlbums,
		reversed: q.Reversed,
	}

	err := f.called(req)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	return answerTo(req).albums, nil
}

// count returns how many calls asked for req.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - int: the number of calls.
func (f *fakeBrowser) count(req request) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[req]
}

// counts returns how many calls asked for each request.
//
// Returns:
//   - map[request]int: the number of calls by request.
func (f *fakeBrowser) counts() map[request]int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return maps.Clone(f.calls)
}

// failWith makes every later call fail with err, or answer again when err is nil.
//
// Parameters:
//   - err: the failure.
func (f *fakeBrowser) failWith(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.fail = err
}

// holdCalls makes every later call wait until the returned channel is closed.
//
// Returns:
//   - chan struct{}: the channel that lets the calls go once closed.
func (f *fakeBrowser) holdCalls() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.hold = make(chan struct{})

	return f.hold
}

// total returns how many calls the fake has seen in all.
//
// Returns:
//   - int: the number of calls.
func (f *fakeBrowser) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	sum := 0
	for _, calls := range f.calls {
		sum += calls
	}

	return sum
}

// called records a call for req and waits while calls are held.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - error: the injected failure, or nil.
func (f *fakeBrowser) called(req request) error {
	f.mu.Lock()
	f.calls[req]++
	fail, hold := f.fail, f.hold
	f.mu.Unlock()

	if hold != nil {
		<-hold
	}

	return fail
}

// albumsReq returns the request for one page of albums.
//
// Parameters:
//   - artist: the artist Ref, or "" for every album.
//   - offset: how many albums come before the page.
//   - limit: the most albums on the page.
//
// Returns:
//   - request: the request.
func albumsReq(artist string, offset, limit int) request {
	return request{ref: artist, offset: offset, limit: limit, sort: catalog.SortAdded, kind: kindAlbums}
}

// tracksReq returns the request for the tracks of an album.
//
// Parameters:
//   - album: the Ref of the album.
//
// Returns:
//   - request: the request.
func tracksReq(album string) request {
	return request{ref: album, offset: 0, limit: 0, sort: catalog.SortAdded, kind: kindAlbumTracks}
}

// answerTo returns what the fake browser returns for a request. A page of albums, artists or
// tracks has up to its limit of entries. They are numbered from its offset out of 1,000 entries,
// so a page at or past the end is empty. A page of albums in an order other than the default
// titles its albums after the order. An album has two tracks.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - answer: the answer.
func answerTo(req request) answer {
	switch req.kind {
	case kindAlbumTracks:
		return answer{albums: catalog.Page[catalog.Album]{}, tracks: []catalog.Track{
			{
				Source: "fake", Ref: req.ref + "/1", Title: "Side A", Artist: "Fake", Album: req.ref,
				Year: 2001, Duration: 3 * time.Minute,
			},
			{
				Source: "fake", Ref: req.ref + "/2", Title: "Side B", Artist: "Fake", Album: req.ref,
				Year: 2001, Duration: 4 * time.Minute,
			},
		}}
	case kindArtists:
		return answer{artists: fakePage(req, func(n int) catalog.Artist {
			return catalog.Artist{
				Source: "fake", Ref: "ar-" + strconv.Itoa(n), Name: "Artist " + strconv.Itoa(n), Albums: 1 + n%5,
			}
		})}
	case kindTracks:
		return answer{trackPage: fakePage(req, func(n int) catalog.Track {
			return catalog.Track{
				Source: "fake", Ref: "tr-" + strconv.Itoa(n), Title: "Track " + strconv.Itoa(n), Artist: "Fake",
				Album: "Album " + strconv.Itoa(n/10), Year: 2000 + n%20, Duration: time.Duration(n) * time.Second,
			}
		})}
	default:
		order := ""
		if req.sort != catalog.SortAdded {
			order = " by " + req.sort.String()
		}

		return answer{albums: fakePage(req, func(n int) catalog.Album {
			return catalog.Album{
				Source: "fake", Ref: req.ref + "/" + strconv.Itoa(n), Title: "Album " + strconv.Itoa(n) + order,
				Artist: req.ref, Year: 1990 + n%30, Tracks: 1 + n%12, Duration: time.Duration(n) * time.Second,
			}
		})}
	}
}

// fakePage returns the requested page of a listing of 1,000 entries.
//
// Parameters:
//   - req: the request.
//   - entry: returns the entry numbered n.
//
// Returns:
//   - catalog.Page[T]: the page.
func fakePage[T any](req request, entry func(n int) T) catalog.Page[T] {
	end := min(req.offset+req.limit, fakeTotal)
	items := make([]T, 0, max(end-req.offset, 0))

	for n := req.offset; n < end; n++ {
		items = append(items, entry(n))
	}

	return catalog.Page[T]{Items: items, Total: fakeTotal}
}

// ask makes the call req stands for on conn.
//
// Parameters:
//   - ctx: the context of the call.
//   - conn: the connection to call.
//   - req: the request.
//
// Returns:
//   - answer: what the call returned.
//   - error: the call's failure, or a failure that says the connection lacks the requested
//     listing.
func ask(ctx context.Context, conn source.Connection, req request) (answer, error) {
	switch req.kind {
	case kindAlbums:
		query := catalog.AlbumQuery{
			Artist: req.ref, Genre: req.genre, Decade: req.decade, Offset: req.offset, Limit: req.limit, Sort: req.sort,
			Reversed: req.reversed,
		}
		page, err := conn.Browser.Albums(ctx, query)

		return answer{albums: page, tracks: nil}, err
	case kindAlbumTracks:
		tracks, err := conn.Browser.AlbumTracks(ctx, req.ref)

		return answer{albums: catalog.Page[catalog.Album]{}, tracks: tracks}, err
	case kindArtists:
		if conn.Artists == nil {
			return answer{}, errNoListing
		}

		page, err := conn.Artists.Artists(ctx, catalog.ArtistQuery{
			Offset: req.offset, Limit: req.limit, Sort: req.artists, Reversed: req.reversed,
		})

		return answer{artists: page}, err
	case kindTracks:
		if conn.Tracks == nil {
			return answer{}, errNoListing
		}

		page, err := conn.Tracks.Tracks(ctx, catalog.TrackQuery{
			Offset: req.offset, Limit: req.limit, Sort: req.tracks, Reversed: req.reversed,
		})

		return answer{trackPage: page}, err
	default:
		return answer{}, fmt.Errorf("unknown request kind %d", req.kind)
	}
}

// askAll makes the requests on a connection one after another and checks that each call gets the
// fake browser's answer.
//
// Parameters:
//   - t: the test.
//   - conn: the connection to call.
//   - reqs: the requests.
func askAll(t *testing.T, conn source.Connection, reqs ...request) {
	t.Helper()

	for _, req := range reqs {
		got, err := ask(t.Context(), conn, req)
		require.NoError(t, err)
		assert.Equal(t, answerTo(req), got, "answer to %+v", req)
	}
}

// browsing returns a connection that only browses b, as a cache built over b alone does.
//
// Parameters:
//   - b: the cache.
//
// Returns:
//   - source.Connection: the connection.
func browsing(b *browser) source.Connection {
	return source.Connection{Browser: b}
}

// listing returns a connection that browses f and lists its artists and its tracks.
//
// Parameters:
//   - f: the fake browser.
//
// Returns:
//   - source.Connection: the connection.
func listing(f *fakeBrowser) source.Connection {
	return source.Connection{Browser: f, Artists: f, Tracks: f}
}

// assertBounded checks a cache's bookkeeping:
//   - its map and its list have as many answers as each other.
//   - its count of rows is the rows of those answers.
//   - that count is within its limit of rows.
//
// Parameters:
//   - t: the test.
//   - b: the cache.
func assertBounded(t *testing.T, b *browser) {
	t.Helper()

	b.mu.Lock()
	defer b.mu.Unlock()

	assert.Len(t, b.entries, b.order.Len())

	kept := 0
	for _, held := range b.entries {
		kept += held.answer.rows()
	}

	assert.Equal(t, kept, b.held, "the cache counts the rows it keeps")
	assert.LessOrEqual(t, b.held, max(b.rows, 0))
}

// scribble changes every album, artist and track in a, as a careless caller might.
//
// Parameters:
//   - a: the answer to change.
func scribble(a *answer) {
	for i := range a.albums.Items {
		a.albums.Items[i].Title = "scribbled"
	}

	for i := range a.artists.Items {
		a.artists.Items[i].Name = "scribbled"
	}

	for i := range a.trackPage.Items {
		a.trackPage.Items[i].Title = "scribbled"
	}

	for i := range a.tracks {
		a.tracks[i].Title = "scribbled"
	}
}
