// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// file is a remote file whose header is being read.
type file struct {
	// fetcher reads the file's byte ranges.
	fetcher Fetcher
	// contentType is the media type the server sent with the file's start.
	contentType string
	// head is the start of the file.
	head []byte
	// size is the file's size in bytes, or -1 when the server does not give it.
	size int64
	// fetches is how many more reads of the header may go to the server.
	fetches int
}

// Reading the header.
const (
	// headSize is how much of the file's start is fetched first, which holds the header of
	// most files.
	headSize = 64 << 10
	// windowSize is the least fetched for a part of the header past the head.
	windowSize = 4 << 10
	// maxFetches is how many more fetches the header may take, so a file whose header is
	// scattered cannot keep the seek waiting.
	maxFetches = 8
	// maxHeader is the most bytes one part of a header may hold, such as a FLAC SEEKTABLE.
	maxHeader = 1 << 20
)

// readHead fetches the start of a file, which also shows whether its server sends ranges.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - fetcher: reads the file's byte ranges.
//
// Returns:
//   - *file: the file, with its head and size.
//   - error: [httpx.ErrNoRanges], or the fetch failure.
func readHead(ctx context.Context, fetcher Fetcher) (*file, error) {
	resp, err := fetcher.Fetch(ctx, 0, headSize-1)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	size, err := httpx.Partial(resp, 0)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	head, err := io.ReadAll(io.LimitReader(resp.Body, headSize))
	if err != nil {
		return nil, fmt.Errorf("read header: %w", httpx.Redact(err))
	}

	return &file{
		fetcher: fetcher, contentType: resp.Header.Get("Content-Type"), head: head, size: size,
		fetches: maxFetches,
	}, nil
}

// at returns the count bytes at off, from the head or from a fetch of their own.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - off: the offset in the file.
//   - count: how many bytes.
//
// Returns:
//   - []byte: the bytes.
//   - error: an unreadable header failure for bytes past the end of the file or a header that
//     takes too many fetches, or the fetch failure.
func (f *file) at(ctx context.Context, off int64, count int) ([]byte, error) {
	end := off + int64(count)

	switch {
	case off < 0 || count < 0 || count > maxHeader:
		return nil, fmt.Errorf("%w: header field out of range", errBadHeader)
	case end <= int64(len(f.head)):
		return f.head[off:end], nil
	case f.size >= 0 && end > f.size:
		return nil, fmt.Errorf("%w: header runs past the end of the file", errBadHeader)
	case f.fetches == 0:
		return nil, fmt.Errorf("%w: header spread over too much of the file", errBadHeader)
	default:
		f.fetches--

		return f.fetch(ctx, off, count)
	}
}

// fetch reads the count bytes at off with a range of their own.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - off: the offset in the file.
//   - count: how many bytes.
//
// Returns:
//   - []byte: the bytes.
//   - error: [httpx.ErrNoRanges], or the fetch failure.
func (f *file) fetch(ctx context.Context, off int64, count int) ([]byte, error) {
	resp, err := f.fetcher.Fetch(ctx, off, off+int64(max(count, windowSize))-1)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	_, err = httpx.Partial(resp, off)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	buf := make([]byte, 0, count)[:count]

	_, err = io.ReadFull(resp.Body, buf)
	if err != nil {
		return nil, fmt.Errorf("read header: %w", httpx.Redact(err))
	}

	return buf, nil
}

// hasAt reports whether b holds text at off.
//
// Parameters:
//   - b: the bytes.
//   - off: the offset.
//   - text: the text.
//
// Returns:
//   - bool: whether the bytes at off are text.
func hasAt(b []byte, off int, text string) bool {
	return len(b) >= off+len(text) && string(b[off:off+len(text)]) == text
}
