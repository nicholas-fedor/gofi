// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// prefiller is a stream body that can wait until it has read ahead, as the read-ahead buffer's reader can.
type prefiller interface {
	// Prime waits until n bytes are read ahead, or the body has ended.
	Prime(ctx context.Context, n int) error
}

// redialer decodes each new connection of a live stream. Each connection says how to connect
// again once it ends, so the rule of the latest connection applies, such as an HLS playlist
// that has ended.
type redialer struct {
	// redial connects to the stream again by the latest connection's rule, or is nil once a
	// connection said it ends the stream. Only the live stream's decode goroutine redials, so it
	// needs no lock.
	redial func(ctx context.Context) (*audio.Stream, error)
	// external decodes the formats gofi has no native decoder for, or is nil.
	external decode.Decoder
}

// Reopening a stream partway through.
const (
	// primeBytes is how much of a reopened stream is read ahead before it plays, about 3 seconds
	// of 320 kbit/s MP3, so the audio thread finds it in memory.
	primeBytes = 128 << 10
	// skipChunk is the most frames decoded at a time while skipping to the offset.
	skipChunk = 4096
	// redialDecodes is how many new connections in a row may fail to decode before a live stream
	// ends. A station joined partway through can start with bytes no decoder takes. So one
	// failure is worth another connection, but a stream that never decodes is not.
	redialDecodes = 3
)

// errLastConnection ends a live stream whose last connection ends it.
var errLastConnection = errors.New("the stream ended with its connection")

var _ decode.Redialer = (*redialer)(nil)

// OpenAt opens item partway through, at offset, for a seek in a track that cannot seek in
// place. The stream may start before offset, as a FLAC seek point or a server's whole-second
// offset does. The decoder still starts at offset exactly, because the frames between are
// decoded and dropped here, off the audio thread. Its read-ahead is filled and its first frames
// are decoded before it is returned.
//
// Parameters:
//   - ctx: bounds the open, and the stream for as long as it plays.
//   - item: the item.
//   - offset: where to start.
//
// Returns:
//   - *decode.Decoded: the decoder, whose length is the whole track's when the stream says it.
//   - [time.Duration]: where the decoder starts in the track.
//   - error: an error wrapping [audio.ErrNotSeekable] for a source or item that cannot open
//     partway through, or the open failure.
func (o *Opener) OpenAt(
	ctx context.Context, item *queue.Item, offset time.Duration,
) (*decode.Decoded, time.Duration, error) {
	player, err := o.sources.Lookup(item.Source)
	if err != nil {
		return nil, 0, err //nolint:wrapcheck // The registry's failure names the unknown source.
	}

	if player.Seek == nil {
		return nil, 0, fmt.Errorf("%s source: %w", item.Source, audio.ErrNotSeekable)
	}

	if offset <= 0 {
		dec, openErr := o.Open(ctx, item)
		if openErr != nil {
			return nil, 0, openErr
		}

		return dec, 0, nil
	}

	stream, err := player.Seek.OpenAt(ctx, item.Ref, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("%s source: %w", item.Source, err)
	}

	dec, start, err := o.decodeAt(ctx, item, stream, offset)
	if err != nil {
		return nil, 0, err
	}

	if body, ok := stream.Body.(prefiller); ok {
		err = body.Prime(ctx, primeBytes)
		if err != nil {
			_ = dec.Stream.Close()

			return nil, 0, fmt.Errorf("%s source: %w", item.Source, err)
		}
	}

	dec, err = o.ahead(ctx, stream, dec)
	if err != nil {
		return nil, 0, fmt.Errorf("%s source: %w", item.Source, err)
	}

	return dec, start, nil
}

// Redial connects to the live stream again and decodes the new connection. A connection that
// does not decode is dropped for another, up to 3 in a row. Each new connection comes through
// the source's own redial and its waits, by the rule of the connection before it.
//
// Parameters:
//   - ctx: bounds the redial, and the connection for as long as it plays.
//
// Returns:
//   - decode.Feed: the new connection.
//   - error: the redial failure, a failure once a connection said it ends the stream, or the
//     last decode failure.
func (d *redialer) Redial(ctx context.Context) (decode.Feed, error) {
	for try := 1; ; try++ {
		if d.redial == nil {
			return decode.Feed{}, errLastConnection
		}

		stream, err := d.redial(ctx)
		if err != nil {
			return decode.Feed{}, err
		}

		d.redial = stream.Redial

		// A station's stream says nothing of its rate ahead.
		in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: 0}

		dec, err := decode.Open(ctx, in, d.external)
		if err == nil {
			return decode.Feed{Decoded: dec, Stop: stream.Body}, nil
		}

		if try >= redialDecodes || ctx.Err() != nil {
			return decode.Feed{}, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
		}
	}
}

// decodeAt decodes a stream its source opened partway through, from offset on. The frames
// between where the stream starts and offset are decoded and dropped.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - item: the item, whose format names the stream's rate.
//   - stream: the stream, which decodeAt takes over.
//   - offset: where playback is to start.
//
// Returns:
//   - *decode.Decoded: the decoder, at offset, whose length is the whole track's when the stream
//     says it.
//   - [time.Duration]: where the decoder now is.
//   - error: the decode failure, after the stream is closed.
func (o *Opener) decodeAt(
	ctx context.Context, item *queue.Item, stream *audio.Stream, offset time.Duration,
) (*decode.Decoded, time.Duration, error) {
	in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: item.Format.SampleRate}

	dec, err := decode.Open(ctx, in, o.external)
	if err != nil {
		return nil, 0, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
	}

	start, err := skipTo(dec, stream.Start, offset)
	if err != nil {
		_ = dec.Stream.Close()

		return nil, 0, err
	}

	dec.Frames = audio.FrameCount(stream.Length, int(dec.Format.SampleRate))

	return dec, start, nil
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

	// Every frame before offset is gone, so the decoder is at offset. Counting the frames back
	// to a duration could put it a fraction of a frame short.
	if skipped >= left {
		return offset, nil
	}

	return start + rate.D(skipped), nil
}
