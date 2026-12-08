// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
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

// wanted names one cover a caller asks for: an album's whole cover, or its cover at the size of
// a smaller picture.
type wanted struct {
	// album is the album's Ref, which its source fetches the cover by.
	album string
	// name is the cache file name of the cover at this size.
	name string
	// whole is the cache file name of the album's whole cover, which a smaller one is made from
	// while the cache holds it.
	whole string
	// side is the side in pixels of the picture the cover is kept for, which is [source.ArtSize]
	// for the whole cover.
	side int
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

// decode decodes a fetched cover and scales it down to the size it is kept at, once a slot is
// free.
//
// Parameters:
//   - ctx: bounds the wait for a slot.
//   - data: the encoded cover.
//   - side: the side in pixels of the picture the cover is kept for.
//
// Returns:
//   - [image.Image]: the scaled cover.
//   - error: the failure of a cover gofi cannot decode, or ctx's error.
func (c *Cache) decode(ctx context.Context, data []byte, side int) (image.Image, error) {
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

	return shrink(img, side), nil
}

// fetch makes a cover and keeps it. A cover for a smaller picture is scaled down from the album's
// whole cover while the cache holds that. Otherwise the cover is fetched from its source and
// scaled down. An album without a cover, or with one that does not decode, is remembered as such.
// Any other failure is not, so the next call asks again.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - src: the album's source.
//   - want: the cover.
//
// Returns:
//   - [image.Image]: the scaled cover.
//   - error: [source.ErrNoArt], the failure of a cover gofi cannot decode, or the fetch failure.
func (c *Cache) fetch(ctx context.Context, src source.ArtFetcher, want *wanted) (image.Image, error) {
	if want.name != want.whole {
		whole, err := c.lookup(want.whole)

		switch {
		case err == nil:
			small := shrink(whole, want.side)

			c.keep(want.name, small)

			return small, nil
		case errors.Is(err, source.ErrNoArt):
			c.remember(want.name)

			return nil, err
		default:
			// The cache holds no whole cover, so the source is asked.
		}
	}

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

	small, err := c.decode(ctx, data, want.side)
	if errors.Is(err, errBadImage) {
		c.remember(want.name)

		return nil, fmt.Errorf("%w: %w (%q)", source.ErrNoArt, err, mediaType)
	}

	if err != nil {
		return nil, err
	}

	c.keep(want.name, small)

	return small, nil
}

// join adds the caller to the fetch of a cover, starting the fetch when none is in progress.
// The fetch keeps none of the caller's cancellation, so it outlives a caller that leaves while
// others still wait.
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

	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
	fetch := &flight{img: nil, err: nil, done: make(chan struct{}), cancel: cancel, waiters: 1}

	c.flights[want.name] = fetch

	c.wg.Go(func() { c.run(fetchCtx, fetch, src, want) })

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
//   - want: the cover.
func (c *Cache) run(ctx context.Context, fetch *flight, src source.ArtFetcher, want *wanted) {
	defer func() {
		if r := recover(); r != nil {
			fetch.img, fetch.err = nil, fmt.Errorf("%w: %v", errPanic, r)
		}

		fetch.cancel()

		c.mu.Lock()

		if c.flights[want.name] == fetch {
			delete(c.flights, want.name)
		}

		c.mu.Unlock()

		close(fetch.done)
	}()

	fetch.img, fetch.err = c.fetch(ctx, src, want)
}
