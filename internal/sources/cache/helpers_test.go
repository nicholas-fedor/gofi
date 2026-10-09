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

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// fakeBrowser is a [sources.Browser] whose answers follow from each request alone, as
// [answerTo] gives them, so a test can tell what any call should return. It counts the calls
// for each request, and it can fail every call or hold every call until it is let go. It ignores
// its context, like a source that finishes an answer after a cancel, so tests see what the cache
// does with such an answer.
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

// fakeTotal is how many albums the fake browser's listing holds.
const fakeTotal = 1000

// errDown is the failure the fake browser returns while its server is down.
var errDown = errors.New("server down")

var _ sources.Browser = (*fakeBrowser)(nil)

// newFakeBrowser returns a fake browser that answers every call at once.
//
// Returns:
//   - *fakeBrowser: the fake.
func newFakeBrowser() *fakeBrowser {
	return &fakeBrowser{calls: map[request]int{}, fail: nil, hold: nil, mu: sync.Mutex{}}
}

// AlbumTracks counts the call and returns the tracks [answerTo] gives.
//
// Parameters:
//   - _: unused.
//   - album: the Ref of the album.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the injected failure.
func (f *fakeBrowser) AlbumTracks(_ context.Context, album string) ([]sources.Track, error) {
	req := tracksReq(album)

	err := f.called(req)
	if err != nil {
		return nil, err
	}

	return answerTo(req).tracks, nil
}

// Albums counts the call and returns the page [answerTo] gives.
//
// Parameters:
//   - _: unused.
//   - q: the page to return.
//
// Returns:
//   - sources.Page[sources.Album]: the page.
//   - error: the injected failure.
func (f *fakeBrowser) Albums(_ context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	req := albumsReq(q.Artist, q.Offset, q.Limit)

	err := f.called(req)
	if err != nil {
		return sources.Page[sources.Album]{}, err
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
//   - limit: the most albums the page holds.
//
// Returns:
//   - request: the request.
func albumsReq(artist string, offset, limit int) request {
	return request{ref: artist, offset: offset, limit: limit, kind: kindAlbums}
}

// tracksReq returns the request for the tracks of an album.
//
// Parameters:
//   - album: the Ref of the album.
//
// Returns:
//   - request: the request.
func tracksReq(album string) request {
	return request{ref: album, offset: 0, limit: 0, kind: kindAlbumTracks}
}

// answerTo returns what the fake browser answers to req. A page holds up to its limit of albums,
// numbered from its offset out of fakeTotal, so a page at or past the end is empty. An album has
// two tracks.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - answer: the answer.
func answerTo(req request) answer {
	if req.kind == kindAlbumTracks {
		return answer{albums: sources.Page[sources.Album]{}, tracks: []sources.Track{
			{
				Source: "fake", Ref: req.ref + "/1", Title: "Side A", Artist: "Fake", Album: req.ref,
				Year: 2001, Duration: 3 * time.Minute,
			},
			{
				Source: "fake", Ref: req.ref + "/2", Title: "Side B", Artist: "Fake", Album: req.ref,
				Year: 2001, Duration: 4 * time.Minute,
			},
		}}
	}

	end := min(req.offset+req.limit, fakeTotal)
	items := make([]sources.Album, 0, max(end-req.offset, 0))

	for n := req.offset; n < end; n++ {
		items = append(items, sources.Album{
			Source: "fake", Ref: req.ref + "/" + strconv.Itoa(n), Title: "Album " + strconv.Itoa(n),
			Artist: req.ref, Year: 1990 + n%30, Tracks: 1 + n%12, Duration: time.Duration(n) * time.Second,
		})
	}

	return answer{albums: sources.Page[sources.Album]{Items: items, Total: fakeTotal}, tracks: nil}
}

// ask makes the call req stands for on b.
//
// Parameters:
//   - ctx: the context of the call.
//   - b: the browser to call.
//   - req: the request.
//
// Returns:
//   - answer: what the call returned.
//   - error: the call's failure.
func ask(ctx context.Context, b sources.Browser, req request) (answer, error) {
	switch req.kind {
	case kindAlbums:
		page, err := b.Albums(ctx, sources.AlbumQuery{Artist: req.ref, Offset: req.offset, Limit: req.limit})

		return answer{albums: page, tracks: nil}, err
	case kindAlbumTracks:
		tracks, err := b.AlbumTracks(ctx, req.ref)

		return answer{albums: sources.Page[sources.Album]{}, tracks: tracks}, err
	default:
		return answer{}, fmt.Errorf("unknown request kind %d", req.kind)
	}
}

// askAll makes each request on b in turn and checks that every call gets the fake browser's
// answer.
//
// Parameters:
//   - t: the test.
//   - b: the browser to call.
//   - reqs: the requests.
func askAll(t *testing.T, b sources.Browser, reqs ...request) {
	t.Helper()

	for _, req := range reqs {
		got, err := ask(t.Context(), b, req)
		require.NoError(t, err)
		assert.Equal(t, answerTo(req), got, "answer to %+v", req)
	}
}

// assertBounded checks that the map and the list of b hold the same answers, and at most b's
// size of them.
//
// Parameters:
//   - t: the test.
//   - b: the cache.
func assertBounded(t *testing.T, b *Browser) {
	t.Helper()

	b.mu.Lock()
	defer b.mu.Unlock()

	assert.Len(t, b.entries, b.order.Len())
	assert.LessOrEqual(t, b.order.Len(), max(b.size, 0))
}

// scribble changes every album and track in a, as a careless caller might.
//
// Parameters:
//   - a: the answer to change.
func scribble(a *answer) {
	for i := range a.albums.Items {
		a.albums.Items[i].Title = "scribbled"
	}

	for i := range a.tracks {
		a.tracks[i].Title = "scribbled"
	}
}
