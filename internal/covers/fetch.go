// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// wanted names one cover a caller asks for, either an album's whole cover or its cover for a
// smaller picture.
type wanted struct {
	// album is the album's Ref, which its source fetches the cover by.
	album string
	// name is the cache file name of the cover at this size.
	name string
	// whole is the cache file name of the album's whole cover, which a smaller one is made from
	// while the cache holds it.
	whole string
	// size is the picture the cover is kept for, in pixels, or the zero point for the whole cover.
	size image.Point
}

// kept is a cover as the cache keeps it.
type kept struct {
	// img holds the cover's pixels.
	img image.Image
	// file is the cover's PNG file.
	file []byte
}

// flight is one fetch in progress, which every caller asking for the same cover waits on.
type flight struct {
	// cover is the cover, set before done closes.
	cover *kept
	// err is the failure of the fetch, set before done closes.
	err error
	// done closes when the fetch ends.
	done chan struct{}
	// cancel ends the fetch, once its last waiter has left.
	cancel context.CancelFunc
	// waiters counts the callers waiting on the fetch.
	waiters int
}

// newWanted names the cover a caller asks for.
//
// Parameters:
//   - from: the origin of the album's source.
//   - album: the album's Ref.
//   - size: the size in pixels the caller draws the cover at. The zero point is the whole cover,
//     and so is a picture with a side over [source.ArtSize].
//
// Returns:
//   - wanted: the cover.
func newWanted(from source.Origin, album string, size image.Point) wanted {
	if size.X <= 0 || size.Y <= 0 || size.X > source.ArtSize || size.Y > source.ArtSize {
		size = image.Point{}
	}

	return wanted{
		album: album, name: fileName(size, from, album), whole: fileName(image.Point{}, from, album), size: size,
	}
}

// take waits for a free slot to fetch a cover from its source, so only a few covers are fetched at
// once.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - func(): gives the slot back.
//   - error: ctx's error.
func (c *Cache) take(ctx context.Context) (func(), error) {
	select {
	case c.fetches <- struct{}{}:
		return func() { <-c.fetches }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for a turn: %w", ctx.Err())
	}
}

// room waits until the covers being decoded or scaled leave room for an image of a size.
//
// The pixels in memory at once are then at most 16 million. An image of more pixels than that waits
// until no other cover is being decoded or scaled.
//
// Parameters:
//   - ctx: bounds the wait.
//   - pixels: how many pixels the image holds.
//
// Returns:
//   - func(): gives the room back.
//   - error: ctx's error.
func (c *Cache) room(ctx context.Context, pixels int) (func(), error) {
	weight := int64(min(max(pixels, 1), decodePixels))

	err := c.decodes.Acquire(ctx, weight)
	if err != nil {
		return nil, fmt.Errorf("wait for room: %w", err)
	}

	return func() { c.decodes.Release(weight) }, nil
}

// decode decodes a fetched cover and scales it down to the size it is kept at, once the covers
// being decoded leave room for it.
//
// Parameters:
//   - ctx: bounds the wait for room.
//   - data: the encoded cover.
//   - size: the picture the cover is kept for, in pixels, or the zero point for the whole cover.
//
// Returns:
//   - [image.Image]: the scaled cover.
//   - error: the failure of a cover gofi cannot decode, or ctx's error.
func (c *Cache) decode(ctx context.Context, data []byte, size image.Point) (image.Image, error) {
	done, err := c.room(ctx, pixelsOf(data))
	if err != nil {
		return nil, fmt.Errorf("decode cover: %w", err)
	}
	defer done()

	img, err := decodeImage(data, source.ArtLimit)
	if err != nil {
		return nil, err
	}

	return shrink(img, size), nil
}

// derive makes a cover for a smaller picture from the album's whole cover, while the cache holds
// that, and keeps it.
//
// Parameters:
//   - ctx: bounds the wait for room.
//   - want: the cover, for a smaller picture than the whole cover.
//
// Returns:
//   - *kept: the scaled cover.
//   - error: [source.ErrNoArt] for an album remembered as having no cover, ctx's error, or a
//     failure when the whole cover is not cached.
func (c *Cache) derive(ctx context.Context, want *wanted) (*kept, error) {
	done, err := c.room(ctx, source.ArtSize*source.ArtSize)
	if err != nil {
		return nil, fmt.Errorf("scale cover: %w", err)
	}

	defer done()

	whole, err := c.lookup(want.whole)
	if err != nil {
		if errors.Is(err, source.ErrNoArt) {
			c.remember(want.name)
		}

		return nil, err
	}

	return c.keep(want.name, shrink(whole, want.size)), nil
}

// fetch makes a cover and keeps it. A cover for a smaller picture is scaled down from the album's
// whole cover while the cache holds that, and any other comes from its source.
//
// Parameters:
//   - ctx: ends the fetch.
//   - src: the album's source.
//   - want: the cover.
//
// Returns:
//   - *kept: the scaled cover.
//   - error: [source.ErrNoArt], the failure of a cover gofi cannot decode, or the fetch failure.
func (c *Cache) fetch(ctx context.Context, src source.ArtFetcher, want *wanted) (*kept, error) {
	if want.name != want.whole {
		small, err := c.derive(ctx, want)

		switch {
		case err == nil:
			return small, nil
		case !errors.Is(err, errNotCached):
			return nil, err
		default:
			// The whole cover is not cached, so the cover is fetched from the source.
		}
	}

	return c.fromSource(ctx, src, want)
}

// fromSource fetches a cover from its source, scales it down, and keeps it, once a slot is free.
//
// Covers are fetched eight at a time, and the timeout counts from the slot. A cover waiting for a
// slot takes no memory. An album without a cover, or with one that does not decode, is remembered
// as having no cover. Any other failure is not remembered, and the next call fetches again.
//
// Parameters:
//   - ctx: ends the fetch.
//   - src: the album's source.
//   - want: the cover.
//
// Returns:
//   - *kept: the scaled cover.
//   - error: [source.ErrNoArt], the failure of a cover gofi cannot decode, or the fetch failure.
func (c *Cache) fromSource(ctx context.Context, src source.ArtFetcher, want *wanted) (*kept, error) {
	done, err := c.take(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch cover: %w", err)
	}

	defer done()

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	body, mediaType, err := src.Art(ctx, want.album)
	if err != nil {
		if errors.Is(err, source.ErrNoArt) {
			c.remember(want.name)
		}

		return nil, fmt.Errorf("fetch cover: %w", err)
	}

	defer func() { _ = body.Close() }()

	data, err := io.ReadAll(io.LimitReader(body, source.ArtLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read cover: %w", err)
	}

	small, err := c.decode(ctx, data, want.size)
	if errors.Is(err, errBadImage) {
		c.remember(want.name)

		return nil, fmt.Errorf("%w: %w (%q)", source.ErrNoArt, err, mediaType)
	}

	if err != nil {
		return nil, err
	}

	return c.keep(want.name, small), nil
}

// join adds the caller to the fetch of a cover, starting the fetch when none is in progress. The
// fetch takes none of the caller's cancellation. It continues when a caller leaves while others
// still wait.
//
// Parameters:
//   - ctx: the caller's context, whose values the fetch keeps.
//   - src: the album's source.
//   - want: the cover.
//
// Returns:
//   - *flight: the fetch to wait on.
func (c *Cache) join(ctx context.Context, src source.ArtFetcher, want *wanted) *flight {
	c.mu.Lock()
	defer c.mu.Unlock()

	if fetch, ok := c.flights[want.name]; ok {
		fetch.waiters++

		return fetch
	}

	fetchCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	fetch := &flight{cover: nil, err: nil, done: make(chan struct{}), cancel: cancel, waiters: 1}

	c.flights[want.name] = fetch

	c.wg.Go(func() { c.run(fetchCtx, fetch, src, want) })

	return fetch
}

// leave takes a caller off a fetch it stops waiting on, and ends the fetch when no caller is left.
// A fetch ended this way is dropped at once, and the next caller starts a new one.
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
//   - want: the cover.
func (c *Cache) run(ctx context.Context, fetch *flight, src source.ArtFetcher, want *wanted) {
	defer func() {
		if r := recover(); r != nil {
			fetch.cover, fetch.err = nil, fmt.Errorf("%w: %v", errPanic, r)
		}

		fetch.cancel()

		c.mu.Lock()

		if c.flights[want.name] == fetch {
			delete(c.flights, want.name)
		}

		c.mu.Unlock()

		close(fetch.done)
	}()

	fetch.cover, fetch.err = c.fetch(ctx, src, want)
}
