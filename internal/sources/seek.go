// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Seeker is a source whose items open partway through, such as a media server's songs, which
// stream forward only and so seek by opening again at the new position.
type Seeker interface {
	// OpenAt returns ref's stream from offset, or from a point before it the stream allows,
	// with [Stream.Start] saying where. It fails with an error wrapping [decode.ErrNotSeekable]
	// when the item cannot open partway through. The caller closes the stream.
	OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error)
}

// prefiller is a stream body that can wait until it has read ahead, as [readahead.Reader] can.
type prefiller interface {
	// Prime waits until n bytes are read ahead, or the body has ended.
	Prime(ctx context.Context, n int) error
}

// redialer decodes each new connection of a live stream.
type redialer struct {
	// redial connects to the stream again.
	redial func(ctx context.Context) (*media.Stream, error)
	// ff is the ffmpeg decoder, or nil.
	ff *ffmpeg.Decoder
}

// Reopening a stream partway through.
const (
	// primeBytes is how much of a reopened stream is read ahead before it plays, about 3 seconds
	// of 320 kbit/s MP3, so the audio thread finds it in memory.
	primeBytes = 128 << 10
	// skipChunk is the most frames decoded at a time while skipping to the offset.
	skipChunk = 4096
	// redialDecodes is how many new connections in a row may fail to decode before a live stream
	// ends. A station joined partway through can start with bytes no decoder takes, so one
	// failure is worth another connection, but a stream that never decodes is not.
	redialDecodes = 3
)

var _ decode.Redialer = (*redialer)(nil)

// OpenAt opens item partway through, at offset, for a seek in a track that cannot seek in
// place. The decoder starts at offset exactly when the stream starts before it, as a FLAC seek
// point or a server's whole-second offset does: the frames between are decoded and dropped
// here, off the audio thread. Its read-ahead is filled before it is returned.
//
// Parameters:
//   - ctx: bounds the open, and the stream for as long as it plays.
//   - item: the item.
//   - offset: where to start.
//
// Returns:
//   - *decode.Decoded: the decoder, whose length is the whole track's when the stream says it.
//   - [time.Duration]: where the decoder starts in the track.
//   - error: an error wrapping [decode.ErrNotSeekable] for a source or item that cannot open
//     partway through, or the open failure.
func (r *Registry) OpenAt(
	ctx context.Context, item *playback.Item, offset time.Duration,
) (*decode.Decoded, time.Duration, error) {
	src, ff, err := r.lookup(item.Source)
	if err != nil {
		return nil, 0, err
	}

	seeker, ok := src.(Seeker)
	if !ok {
		return nil, 0, fmt.Errorf("%s source: %w", item.Source, decode.ErrNotSeekable)
	}

	if offset <= 0 {
		dec, openErr := r.Open(ctx, item)
		if openErr != nil {
			return nil, 0, openErr
		}

		return dec, 0, nil
	}

	stream, err := seeker.OpenAt(ctx, item.Ref, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("%s source: %w", item.Source, err)
	}

	in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: item.Format.SampleRate}

	dec, err := decode.Open(ctx, in, external(ff))
	if err != nil {
		return nil, 0, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
	}

	start, err := skipTo(dec, stream.Start, offset)
	if err != nil {
		_ = dec.Stream.Close()

		return nil, 0, err
	}

	dec.Frames = dec.Format.SampleRate.N(stream.Length)

	if body, ok := stream.Body.(prefiller); ok {
		err = body.Prime(ctx, primeBytes)
		if err != nil {
			_ = dec.Stream.Close()

			return nil, 0, fmt.Errorf("%s source: %w", item.Source, err)
		}
	}

	return dec, start, nil
}

// CanOpenAt reports whether item's source opens items partway through.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the source is a [Seeker].
func (r *Registry) CanOpenAt(item *playback.Item) bool {
	src, _, err := r.lookup(item.Source)
	if err != nil {
		return false
	}

	_, ok := src.(Seeker)

	return ok
}

// Redial connects to the live stream again and decodes the new connection. A connection that
// does not decode is dropped for another, up to [redialDecodes] in a row, each through the
// source's own redial and its waits.
//
// Parameters:
//   - ctx: bounds the redial, and the connection for as long as it plays.
//
// Returns:
//   - decode.Feed: the new connection.
//   - error: the redial failure, or the last decode failure.
func (d *redialer) Redial(ctx context.Context) (decode.Feed, error) {
	for try := 1; ; try++ {
		stream, err := d.redial(ctx)
		if err != nil {
			return decode.Feed{}, err
		}

		// A station's stream says nothing of its rate ahead.
		in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: 0}

		dec, err := decode.Open(ctx, in, external(d.ff))
		if err == nil {
			return decode.Feed{Decoded: dec, Stop: stream.Body}, nil
		}

		if try >= redialDecodes || ctx.Err() != nil {
			return decode.Feed{}, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
		}
	}
}

// skipTo decodes and drops the frames from where a stream starts to offset.
//
// Parameters:
//   - dec: the decoder, at start.
//   - start: where the stream starts in the track.
//   - offset: where playback is to start.
//
// Returns:
//   - [time.Duration]: where the decoder now is, offset unless the stream ended first or started
//     after it.
//   - error: the decode failure.
func skipTo(dec *decode.Decoded, start, offset time.Duration) (time.Duration, error) {
	rate := dec.Format.SampleRate
	left := rate.N(offset - start)

	if left <= 0 {
		return start, nil
	}

	scratch := make([][2]float64, 0, skipChunk)[:min(left, skipChunk)]
	skipped := 0

	for skipped < left {
		read, ok := dec.Stream.Stream(scratch[:min(left-skipped, len(scratch))])

		skipped += read

		if !ok || read == 0 {
			break
		}
	}

	err := dec.Stream.Err()
	if err != nil {
		return 0, fmt.Errorf("decode: %w", err)
	}

	// Every frame before offset is gone, so the decoder is at offset, which counting the frames
	// back to a duration could put a fraction of a frame short of.
	if skipped >= left {
		return offset, nil
	}

	return start + rate.D(skipped), nil
}
