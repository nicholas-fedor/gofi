// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"context"
	"io"
)

// Resume says where a stream's body starts in its file and how to fetch the rest from a byte
// once the connection drops.
type Resume struct {
	// Refetch fetches the file from a byte to its end.
	Refetch Refetch
	// Start is the byte of the file the body starts at.
	Start int64
}

// shaped is a stream reshaped on its way to the read-ahead, closed through the resuming body
// under it.
type shaped struct {
	io.Reader
	io.Closer
}

// Open reads a file's body ahead of the decoder, resuming after a dropped or stalled connection.
// The resumes happen on the read-ahead's own goroutine, never on the audio thread, and are
// logged to the logger ctx carries.
//
// Parameters:
//   - ctx: bounds the stream and its refetches, and carries the logger.
//   - body: the response body.
//   - resume: where the body starts and how to fetch the rest.
//   - limit: how many bytes to read ahead, or 0 for [DefaultLimit].
//
// Returns:
//   - *Reader: the stream.
func Open(ctx context.Context, body io.ReadCloser, resume Resume, limit int) *Reader {
	return New(newResuming(ctx, body, resume.Start, resume.Refetch), limit)
}

// OpenShaped reads a file's body ahead of the decoder as [Open] does, with shape turning the
// resumed body into what the decoder reads, such as a header spliced before it. A shape that
// reads the body as it is built, such as to find a frame's start, reads it on the caller's
// goroutine, so a resume while it reads happens and is logged there. Every later read happens
// on the read-ahead's goroutine. Neither is the audio thread.
//
// Parameters:
//   - ctx: bounds the stream and its refetches, and carries the logger.
//   - body: the response body.
//   - resume: where the body starts and how to fetch the rest.
//   - limit: how many bytes to read ahead, or 0 for [DefaultLimit].
//   - shape: reads the resumed body as the decoder needs it.
//
// Returns:
//   - *Reader: the stream.
//   - error: the shape's failure, after the body is closed.
func OpenShaped(
	ctx context.Context, body io.ReadCloser, resume Resume, limit int, shape func(io.Reader) (io.Reader, error),
) (*Reader, error) {
	resumed := newResuming(ctx, body, resume.Start, resume.Refetch)

	reader, err := shape(resumed)
	if err != nil {
		_ = resumed.Close()

		return nil, err
	}

	return New(shaped{Reader: reader, Closer: resumed}, limit), nil
}
