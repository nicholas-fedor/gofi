// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Cache keeps album covers on disk, scaled down to at most [source.ArtSize] pixels a side. It
// fetches a cover once however many callers ask for it at the same time, and remembers the
// albums without a cover for [Options.MissTTL]. A Cache is safe for concurrent use.
type Cache struct {
	// encoder writes the kept covers, reusing its buffers from one cover to the next.
	encoder png.Encoder
	// flights holds the fetches in progress, by cache file name.
	flights map[string]*flight
	// watchers holds a one-slot channel for each caller of [Cache.Stored], which a stored cover
	// fills.
	watchers map[chan struct{}]struct{}
	// decodes holds a slot for each cover being decoded, so a screen of covers decodes a few
	// at a time rather than all at once.
	decodes chan struct{}
	// dir is the cache directory.
	dir string
	// wg tracks the fetches in progress.
	wg sync.WaitGroup
	// budget is the most bytes the cached files may hold.
	budget int64
	// used is how many bytes the cached files hold, as the last sweep found them and the writes
	// since added to it.
	used atomic.Int64
	// missTTL is how long an album without a cover is remembered.
	missTTL time.Duration
	// timeout bounds one fetch.
	timeout time.Duration
	// mu guards flights, each flight's waiters and watchers.
	mu sync.Mutex
	// swept reports whether used holds a sweep's count yet.
	swept atomic.Bool
}

// Options configure a [Cache]. A field left at zero takes its default.
type Options struct {
	// Dir is the cache directory, such as [dirs.Dirs.Art]. It is created on the first write.
	Dir string
	// Budget is the most bytes the cached files may hold, or 0 for 256 MiB. The least
	// recently used covers are removed to stay within it.
	Budget int64
	// MissTTL is how long an album without a cover is remembered, or 0 for a day.
	MissTTL time.Duration
	// Timeout bounds one fetch from a source, or 0 for 15 seconds.
	Timeout time.Duration
}

// flight is one fetch in progress, which every caller asking for the same cover waits on.
type flight struct {
	// img is the cover, set before done closes.
	img image.Image
	// err is the fetch's failure, set before done closes.
	err error
	// done closes when the fetch ends.
	done chan struct{}
	// cancel ends the fetch, once its last waiter has left.
	cancel context.CancelFunc
	// waiters counts the callers waiting on the fetch.
	waiters int
}

// Cache defaults.
const (
	// defaultBudget is the default size of the cache, enough for about six hundred covers of 600
	// pixels a side.
	defaultBudget = 256 << 20
	// defaultMissTTL is how long an album without a cover is remembered by default.
	defaultMissTTL = 24 * time.Hour
	// defaultTimeout bounds one fetch by default.
	defaultTimeout = 15 * time.Second
	// maxDecodes is how many covers decode at once.
	maxDecodes = 2
)

var (
	// errNoDir is returned by [New] when [Options.Dir] is empty.
	errNoDir = errors.New("the art cache has no directory")
	// errBadImage is returned for a cover that is not a PNG, JPEG, GIF or WebP image gofi can
	// decode, or one too large to decode.
	//
	// [Cache.Load] returns it wrapped with [source.ErrNoArt] and remembers the album as one without
	// a cover, because fetching it again gives the same bytes.
	errBadImage = errors.New("the cover is not an image gofi decodes")
	// errPanic is returned when a fetch panics, so its waiters still get an answer.
	errPanic = errors.New("the cover fetch panicked")
	// errNotCached is returned when the cache holds no answer for a cover.
	errNotCached = errors.New("the cover is not cached")
)

// New returns a cache in opts.Dir. It touches no file until the first fetch.
//
// Parameters:
//   - opts: the cache's directory and limits.
//
// Returns:
//   - *Cache: the cache.
//   - error: a failure for an empty directory.
func New(opts Options) (*Cache, error) {
	if opts.Dir == "" {
		return nil, errNoDir
	}

	return &Cache{
		flights:  map[string]*flight{},
		watchers: map[chan struct{}]struct{}{},
		// Each decode can take hundreds of megabytes at worst, so only a few run at once.
		decodes: make(chan struct{}, maxDecodes),
		dir:     opts.Dir,
		wg:      sync.WaitGroup{},
		budget:  cmp.Or(opts.Budget, defaultBudget),
		used:    atomic.Int64{},
		swept:   atomic.Bool{},
		encoder: png.Encoder{CompressionLevel: png.DefaultCompression, BufferPool: &encoderPool{pool: sync.Pool{}}},
		missTTL: cmp.Or(opts.MissTTL, defaultMissTTL),
		timeout: cmp.Or(opts.Timeout, defaultTimeout),
		mu:      sync.Mutex{},
	}, nil
}

// Load returns an album's cover. It answers from the disk when the cache holds the cover or
// remembers that the album has none. Otherwise it fetches the cover from src and scales it down,
// then keeps it. Callers asking for the same cover at the same time share one fetch, which ends
// once every one of them has gone. A cover that cannot be written to disk is still returned,
// and fetched again next time.
//
// Parameters:
//   - ctx: bounds the wait. The fetch runs for as long as any caller waits, within the timeout.
//   - src: the album's source.
//   - key: the source's key, such as "local" or "subsonic:3".
//   - album: the album's Ref in its source.
//
// Returns:
//   - [image.Image]: the cover, an [*image.RGBA] at most [source.ArtSize] pixels a side. The
//     callers that share a fetch share the image, so none may change it.
//   - error: [source.ErrNoArt] for an album without a cover. For one whose image does not
//     decode, it also says the image does not decode. Otherwise the context's end or the source's
//     failure.
func (c *Cache) Load(ctx context.Context, src source.ArtFetcher, key, album string) (image.Image, error) {
	name := fileName(key, album)

	img, err := c.lookup(name)

	switch {
	case err == nil:
		return img, nil
	case !errors.Is(err, errNotCached):
		return nil, err
	default:
		// The cache holds no answer, so the source is asked.
	}

	fetch := c.join(ctx, src, name, album)

	select {
	case <-fetch.done:
		if fetch.err != nil {
			return nil, fetch.err
		}

		return fetch.img, nil
	case <-ctx.Done():
		c.leave(name, fetch)

		return nil, fmt.Errorf("load cover: %w", ctx.Err())
	}
}

// Stored tells of each cover the cache stores from now on, so a caller that found no file for a
// cover with [Cache.Path] knows to look again. A cover stored while the caller has not taken the
// last one yet is told of once: the caller looks for every cover it wants anyway. The channel
// closes when ctx ends.
//
// Parameters:
//   - ctx: ends the subscription.
//
// Returns:
//   - <-chan struct{}: receives once a cover is stored.
func (c *Cache) Stored(ctx context.Context) <-chan struct{} {
	// One slot keeps the latest news without making the store wait for the caller.
	stored := make(chan struct{}, 1)

	c.mu.Lock()

	c.watchers[stored] = struct{}{}
	c.mu.Unlock()

	context.AfterFunc(ctx, func() {
		c.mu.Lock()
		defer c.mu.Unlock()

		delete(c.watchers, stored)
		close(stored)
	})

	return stored
}

// Wait blocks until every fetch in progress has ended, such as before the program exits.
func (c *Cache) Wait() {
	c.wg.Wait()
}

// decode decodes a cover and scales it down, once a decode slot is free.
//
// Parameters:
//   - ctx: bounds the wait for a slot.
//   - data: the encoded cover.
//
// Returns:
//   - [image.Image]: the scaled cover.
//   - error: the failure of a cover gofi cannot decode, or ctx's error.
func (c *Cache) decode(ctx context.Context, data []byte) (image.Image, error) {
	select {
	case c.decodes <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("decode cover: %w", ctx.Err())
	}

	defer func() { <-c.decodes }()

	img, err := decodeImage(data, source.ArtLimit)
	if err != nil {
		return nil, err
	}

	return shrink(img), nil
}

// fetch fetches a cover from its source and scales it down, then keeps it. An album without a
// cover, or with one that does not decode, is remembered as such. Any other failure is not, so
// the next call asks again.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - src: the album's source.
//   - name: the cache file name.
//   - album: the album's Ref.
//
// Returns:
//   - [image.Image]: the scaled cover.
//   - error: [source.ErrNoArt], the failure of a cover gofi cannot decode, or the fetch failure.
func (c *Cache) fetch(ctx context.Context, src source.ArtFetcher, name, album string) (image.Image, error) {
	body, mediaType, err := src.Art(ctx, album)
	if err != nil {
		if errors.Is(err, source.ErrNoArt) {
			c.remember(name)
		}

		return nil, fmt.Errorf("fetch cover: %w", err)
	}

	defer func() { _ = body.Close() }()

	data, err := io.ReadAll(io.LimitReader(body, source.ArtLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read cover: %w", err)
	}

	small, err := c.decode(ctx, data)
	if errors.Is(err, errBadImage) {
		c.remember(name)

		return nil, fmt.Errorf("%w: %w (%q)", source.ErrNoArt, err, mediaType)
	}

	if err != nil {
		return nil, err
	}

	c.keep(name, small)

	return small, nil
}

// join adds the caller to the fetch of a cover, starting the fetch when none is in progress.
// The fetch keeps none of the caller's cancellation, so it outlives a caller that leaves while
// others still wait.
//
// Parameters:
//   - ctx: the caller's context, whose values the fetch keeps.
//   - src: the album's source.
//   - name: the cache file name.
//   - album: the album's Ref.
//
// Returns:
//   - *flight: the fetch to wait on.
func (c *Cache) join(ctx context.Context, src source.ArtFetcher, name, album string) *flight {
	c.mu.Lock()
	defer c.mu.Unlock()

	if fetch, ok := c.flights[name]; ok {
		fetch.waiters++

		return fetch
	}

	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
	fetch := &flight{img: nil, err: nil, done: make(chan struct{}), cancel: cancel, waiters: 1}

	c.flights[name] = fetch

	c.wg.Go(func() { c.run(fetchCtx, fetch, src, name, album) })

	return fetch
}

// leave takes a caller off a fetch it stops waiting on, and ends the fetch when no caller is
// left. A fetch that ended so is dropped at once, so the next caller starts a new one.
//
// Parameters:
//   - name: the cache file name.
//   - fetch: the fetch.
func (c *Cache) leave(name string, fetch *flight) {
	c.mu.Lock()
	defer c.mu.Unlock()

	fetch.waiters--

	if fetch.waiters > 0 {
		return
	}

	fetch.cancel()

	if c.flights[name] == fetch {
		delete(c.flights, name)
	}
}

// run fetches a cover for a flight and hands the answer to its waiters. A panic becomes the
// flight's failure, so no waiter is left waiting and the terminal is never left broken.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - fetch: the flight.
//   - src: the album's source.
//   - name: the cache file name.
//   - album: the album's Ref.
func (c *Cache) run(ctx context.Context, fetch *flight, src source.ArtFetcher, name, album string) {
	defer func() {
		if r := recover(); r != nil {
			fetch.img, fetch.err = nil, fmt.Errorf("%w: %v", errPanic, r)
		}

		fetch.cancel()

		c.mu.Lock()

		if c.flights[name] == fetch {
			delete(c.flights, name)
		}

		c.mu.Unlock()

		close(fetch.done)
	}()

	fetch.img, fetch.err = c.fetch(ctx, src, name, album)
}

// tell tells every caller of [Cache.Stored] that a cover was stored, without waiting for any.
func (c *Cache) tell() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for stored := range c.watchers {
		select {
		case stored <- struct{}{}:
		default:
			// The caller has not taken the last news yet, which covers this one.
		}
	}
}
