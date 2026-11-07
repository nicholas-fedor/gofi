// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"context"
	"errors"
	"io"
	"time"
)

// Stream is an open media stream.
type Stream struct {
	// Body is the encoded audio. It implements io.Seeker when the stream can seek.
	Body io.ReadCloser
	// Redial connects to a live stream again after its connection ends, such as an internet radio
	// station's. It retries until it gives up. It is nil for a stream that ends with its connection.
	// The stream it returns carries its own Redial, which applies once that connection ends.
	Redial func(ctx context.Context) (*Stream, error)
	// Live carries what a live stream says about itself and has on air, or nil for a stream that
	// says nothing. It is the same feed across the stream's redials.
	Live *LiveFeed
	// Path is the local file Body reads, or "" for a stream from anywhere else. A decoder that
	// reads a file by its path uses it.
	Path string
	// Codec is the format the body's bytes arrive in, which says how to decode them.
	Codec Codec
	// Start is where Body starts in the track for a stream a source opened partway through, or
	// 0.
	Start time.Duration
	// Length is the whole track's length for a stream that starts partway through it, or 0 when
	// the stream does not say.
	Length time.Duration
}

// ErrNotSeekable is returned for a stream that cannot seek. A seek of a live stream returns it,
// and so does a source that cannot open a track partway through.
var ErrNotSeekable = errors.New("track is not seekable")
