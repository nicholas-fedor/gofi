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
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Cache stores album covers on disk. It stores an album's whole cover scaled down to at most
// [source.ArtSize] pixels a side, and a copy at each smaller size a caller draws it at, so a
// screen of small pictures reads small files. Callers that load the same cover together share one
// fetch. The cache remembers the albums without a cover for [Options.MissTTL]. A Cache is safe for
// concurrent use.
type Cache struct {
	// encoder writes the kept covers, reusing its buffers from one cover to the next.
	encoder png.Encoder
	// flights holds the fetches in progress, by cache file name.
	flights map[string]*flight
	// watchers holds a one-slot channel for each caller of [Cache.Stored], which a stored cover
	// fills.
	watchers map[chan struct{}]struct{}
	// decodes holds the pixels of the covers being decoded or scaled, up to 16 million at once,
	// which bounds the memory they take whatever their sizes.
	decodes *semaphore.Weighted
	// fetches has a slot for each cover being fetched from its source. A cover waiting for a slot
	// takes no memory for its bytes.
	fetches chan struct{}
	// dir is the cache directory.
	dir string
	// wg tracks the fetches in progress.
	wg sync.WaitGroup
	// budget is the most bytes the cached files may take.
	budget int64
	// used is how many bytes the cached files take, as the last sweep found them and the writes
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
	// Budget is the most bytes the cached files may take, or 0 for 256 MiB. The least
	// recently used covers are removed to stay within it.
	Budget int64
	// MissTTL is how long an album without a cover is remembered, or 0 for a day.
	MissTTL time.Duration
	// Timeout bounds one fetch from a source, or 0 for 15 seconds.
	Timeout time.Duration
}

// Cache defaults.
const (
	// defaultBudget is the default size of the cache, enough for about six hundred whole covers of
	// 600 pixels a side, or about six thousand kept at 160 pixels, the size of a grid's card in
	// cells of 10 pixels.
	defaultBudget = 256 << 20
	// defaultMissTTL is how long an album without a cover is remembered by default.
	defaultMissTTL = 24 * time.Hour
	// defaultTimeout bounds one fetch by default.
	defaultTimeout = 15 * time.Second
	// decodePixels is how many pixels the covers being decoded or scaled may hold together. A
	// decoded pixel takes up to 4 bytes, so they take about 64 MiB at most. Covers of two million
	// pixels decode eight at a time, and a cover of more pixels than this limit decodes alone.
	decodePixels = 16 << 20
	// maxFetches is how many covers are fetched from their sources at once. A fetched cover takes
	// memory for its whole encoded image, up to 16 MiB, until it has decoded.
	maxFetches = 8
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
	// errPanic is returned when a fetch panics. Without it, the waiters of the fetch would get no
	// answer.
	errPanic = errors.New("the cover fetch panicked")
	// errNotCached is returned for a cover the cache has neither stored nor marked as missing.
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
		decodes:  semaphore.NewWeighted(decodePixels),
		fetches:  make(chan struct{}, maxFetches),
		dir:      opts.Dir,
		wg:       sync.WaitGroup{},
		budget:   cmp.Or(opts.Budget, defaultBudget),
		used:     atomic.Int64{},
		swept:    atomic.Bool{},
		encoder:  png.Encoder{CompressionLevel: png.DefaultCompression, BufferPool: &encoderPool{pool: sync.Pool{}}},
		missTTL:  cmp.Or(opts.MissTTL, defaultMissTTL),
		timeout:  cmp.Or(opts.Timeout, defaultTimeout),
		mu:       sync.Mutex{},
	}, nil
}

// Load returns an album's cover for a picture of one size. It takes the result from the disk when
// the cache has stored the cover for that picture or remembers that the album has none. Otherwise
// it makes the cover from the album's whole cover, when the cache has stored that, or fetches the
// cover from the album's source and scales it down. Then it stores the cover. Callers that load
// the same cover together share one fetch, which ends once every one of them has gone. A cover
// that cannot be written to disk is still returned, and fetched again next time.
//
// Parameters:
//   - ctx: bounds the wait. The fetch runs for as long as any caller waits, within the timeout.
//   - src: the album's source.
//   - key: the source's key, such as "local" or "subsonic:3".
//   - album: the album's Ref in its source.
//   - size: the picture the caller draws the cover in, in pixels, or the zero point for the whole
//     cover. A picture with a side over [source.ArtSize] is the whole cover too.
//
// Returns:
//   - [image.Image]: the cover, an [*image.RGBA]. The whole cover is at most [source.ArtSize]
//     pixels a side. A cover for a smaller picture is the part at the cover's center that fills
//     the picture, at the picture's size unless the source's own has fewer pixels. The callers
//     that share a fetch share the image, so none may change it.
//   - error: [source.ErrNoArt] for an album without a cover. For one whose image does not
//     decode, it also says the image does not decode. Otherwise the context's end or the source's
//     failure.
func (c *Cache) Load(
	ctx context.Context, src source.ArtFetcher, key, album string, size image.Point,
) (image.Image, error) {
	want := newWanted(key, album, size)

	img, err := c.lookup(want.name)

	switch {
	case err == nil:
		return img, nil
	case !errors.Is(err, errNotCached):
		return nil, err
	default:
		// The cover is not cached. It is made from the whole cover or fetched from the source.
	}

	cover, err := c.fetched(ctx, src, &want)
	if err != nil {
		return nil, err
	}

	return cover.img, nil
}

// Picture returns an album's cover for a picture of one size, as the PNG file the cache stores of
// it. A caller that shows PNG images needs no pixels for the cover. Picture finds the cover as
// [Cache.Load] does.
//
// Parameters:
//   - ctx: bounds the wait. The fetch runs for as long as any caller waits, within the timeout.
//   - src: the album's source.
//   - key: the source's key, such as "local" or "subsonic:3".
//   - album: the album's Ref in its source.
//   - size: the picture the caller draws the cover in, in pixels, or the zero point for the whole
//     cover. A picture with a side over [source.ArtSize] is the whole cover too.
//
// Returns:
//   - []byte: the PNG file, which the caller must not change. It holds the picture [Cache.Load]
//     returns.
//   - error: [source.ErrNoArt] for an album without a cover, or else the context's end or the
//     source's failure.
func (c *Cache) Picture(
	ctx context.Context, src source.ArtFetcher, key, album string, size image.Point,
) ([]byte, error) {
	want := newWanted(key, album, size)

	file, err := c.read(want.name)

	switch {
	case err == nil:
		return file, nil
	case !errors.Is(err, errNotCached):
		return nil, err
	default:
		// The cover is not cached. It is made from the whole cover or fetched from the source.
	}

	cover, err := c.fetched(ctx, src, &want)
	if err != nil {
		return nil, err
	}

	return cover.file, nil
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

// fetched returns a cover that is not cached, from the fetch its callers share. A caller whose
// context ends first leaves the fetch.
//
// Parameters:
//   - ctx: bounds the wait.
//   - src: the album's source.
//   - want: the cover.
//
// Returns:
//   - *kept: the cover.
//   - error: the failure of the fetch, or the context's error.
func (c *Cache) fetched(ctx context.Context, src source.ArtFetcher, want *wanted) (*kept, error) {
	fetch := c.join(ctx, src, want)

	select {
	case <-fetch.done:
		if fetch.err != nil {
			return nil, fetch.err
		}

		return fetch.cover, nil
	case <-ctx.Done():
		c.leave(want.name, fetch)

		return nil, fmt.Errorf("load cover: %w", ctx.Err())
	}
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
