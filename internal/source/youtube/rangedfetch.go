// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// next opens the next range. A request that did not reach YouTube, or whose answer did not come
// back, counts as a drop and is asked again by the next step.
//
// Returns:
//   - [io.ReadCloser]: the range's body, or nil when there is none to read now.
//   - error: nil with no body for a request to ask again, or the failure.
func (r *rangedReader) next() (io.ReadCloser, error) {
	err := r.open()

	switch {
	case unreached(err):
		return nil, r.dropped(err)
	case err != nil:
		return nil, err
	default:
		body := r.current()
		if body == nil {
			return nil, fmt.Errorf("read audio: %w", context.Cause(r.ctx))
		}

		return body, nil
	}
}

// open requests the next range. It renews the URL once when YouTube refuses it as expired, as
// YouTube does once a stream has played past the URL's lifetime.
//
// Returns:
//   - error: a bare [io.EOF] for a file of unknown size that ended with the range before, or
//     the request or renewal failure.
func (r *rangedReader) open() error {
	err := r.request()
	if expired(err) {
		err = r.renew()
		if err == nil {
			err = r.request()
		}
	}

	return err
}

// renew replaces the refused URL with a fresh one of the same format: the one the cache keeps
// when another open renewed it already, or a new resolve, which the cache then keeps. The
// refused URL leaves the cache.
//
// Returns:
//   - error: [ErrFormatChanged] when the format now serves another file, or the run's failure.
func (r *rangedReader) renew() error {
	cache := r.src.cache

	cache.drop(r.ref, r.file)

	fresh, ok := cache.fresh(r.ref)
	if !ok || fresh.formatID != r.file.formatID {
		var err error

		fresh, err = r.src.resolvePlay(r.ctx, r.ref, r.file.formatID)
		if err != nil {
			return fmt.Errorf("renew audio link: %w", err)
		}

		cache.keep(r.ref, fresh)
	}

	if !fresh.fetchable() || (r.size >= 0 && fresh.size >= 0 && fresh.size != r.size) {
		return fmt.Errorf("renew audio link: %w", ErrFormatChanged)
	}

	r.file = fresh

	return nil
}

// request asks once for the next range, with the URL the reader holds. The first request of an
// open makes it alone. The open resolves a cached URL YouTube refuses once more. For a fresh URL,
// it falls back to yt-dlp's download, since a URL resolved a moment ago that YouTube refuses
// would be refused again.
//
// Returns:
//   - error: a bare [io.EOF] for a file of unknown size that ended with the range before, or
//     the request failure.
func (r *rangedReader) request() error {
	last := r.pos + r.file.chunk - 1
	if r.size >= 0 {
		last = min(last, r.size-1)
	}

	resp, err := r.src.getRange(r.ctx, r.file, r.pos, last)

	status, refused := errors.AsType[*StatusError](err)
	if refused && r.size < 0 && status.Code == http.StatusRequestedRangeNotSatisfiable {
		r.size = r.pos

		return io.EOF
	}

	if err != nil {
		return err
	}

	return r.take(resp, last)
}

// take reads the next range from a response, learning the file's size from it.
//
// Parameters:
//   - resp: the response to a request from r.pos to last.
//   - last: the last byte asked for.
//
// Returns:
//   - error: [httpx.ErrNoRanges] for a response that does not start at r.pos, or
//     [ErrFormatChanged] for one of a file of another size.
func (r *rangedReader) take(resp *http.Response, last int64) error {
	// The whole file, from a server that sends no ranges, ends with its body.
	size, end := resp.ContentLength, int64(-1)
	if size >= 0 {
		end = size
	}

	if resp.StatusCode == http.StatusPartialContent {
		total, err := httpx.Partial(resp, r.pos)
		if err != nil {
			_ = resp.Body.Close()

			return fmt.Errorf("read audio: %w", err)
		}

		size, end = total, last+1
	}

	if r.size >= 0 && size >= 0 && size != r.size {
		_ = resp.Body.Close()

		return fmt.Errorf("read audio: %w", ErrFormatChanged)
	}

	if size >= 0 {
		r.size, end = size, min(end, size)
	}

	r.end = end

	r.mu.Lock()
	defer r.mu.Unlock()

	// A stream closed while the range was asked for keeps no body.
	if r.ctx.Err() != nil {
		_ = resp.Body.Close()

		return fmt.Errorf("read audio: %w", context.Cause(r.ctx))
	}

	r.body = readahead.NewStallGuard(resp.Body, r.idle)

	return nil
}

// unreached reports whether a request failed before YouTube answered it, as the HTTP client's
// [url.Error] says, such as for a connection that could not be made or dropped.
//
// Parameters:
//   - err: the request failure, or nil.
//
// Returns:
//   - bool: whether the request is worth asking again.
func unreached(err error) bool {
	var urlErr *url.Error

	return errors.As(err, &urlErr)
}
