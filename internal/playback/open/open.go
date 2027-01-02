// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Recorder keeps what a live stream said about itself as it opened, such as the details of the
// station that streams it.
type Recorder interface {
	// Record keeps what the stream of item said about itself. It logs its own failures, since the
	// stream plays whether they are kept or not.
	Record(ctx context.Context, item *queue.Item, live audio.Live)
}

// ItemOpener opens queue items for decoding.
type ItemOpener interface {
	// Open returns a decoder for item, which the controller closes when done. A live stream's
	// decoder has the stream's [audio.LiveFeed] in Live.
	Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error)
	// OpenAt opens item partway through, for seeking in a track that cannot seek in place, such as
	// a song a media server streams.
	//
	// It returns a decoder, which the controller closes when done, that starts at offset, or as
	// near it as the stream allows, with its read-ahead filled, and the position in the track it
	// starts at.
	OpenAt(ctx context.Context, item *queue.Item, offset time.Duration) (*decode.Decoded, time.Duration, error)
	// CanOpenAt reports whether item's source can open it partway through at all. It must answer at
	// once, without I/O.
	CanOpenAt(item *queue.Item) bool
}

// Opener opens the controller's items through their sources and decodes them, as the playback
// controller's opener.
type Opener struct {
	// sources look the items' sources up.
	sources *source.Registry
	// external decodes the formats gofi has no native decoder for, or is nil.
	external decode.Decoder
	// recorder keeps what live streams say about themselves, or is nil.
	recorder Recorder
}

// The opener opens the controller's items as its jobs ask.
var _ ItemOpener = (*Opener)(nil)

// New returns an opener of the items of the registered sources, decoding through ffmpeg where gofi
// has no native decoder.
//
// Parameters:
//   - srcs: the registered sources.
//   - ff: ffmpeg, or nil when it is not installed.
//   - rec: keeps what each live stream says about itself as it opens, or nil.
//
// Returns:
//   - *Opener: the opener.
func New(srcs *source.Registry, ff *ffmpeg.Decoder, rec Recorder) *Opener {
	o := &Opener{sources: srcs, external: nil, recorder: rec}
	if ff != nil {
		o.external = ff
	}

	return o
}

// CanOpenAt reports whether item's source opens items partway through.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the source's player can seek.
func (o *Opener) CanOpenAt(item *queue.Item) bool {
	player, err := o.sources.Lookup(item.Source)

	return err == nil && player.Seek != nil
}

// Live reports whether item's source plays live streams.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the source's player says its items are live.
func (o *Opener) Live(item *queue.Item) bool {
	player, err := o.sources.Lookup(item.Source)

	return err == nil && player.Live
}

// Open opens item through its source and decodes it.
//
// A stream from anywhere but a local file decodes ahead of the audio thread, so a server that
// stalls plays silence rather than holding up the device.
//
// A live stream, such as an internet radio station's, also redials when its connection ends. What a
// live stream says about itself is recorded before the decoder is returned, so the snapshot that
// shows it comes after the record. The decoder has the stream's feed, and the revision of the source it came from.
//
// Parameters:
//   - ctx: bounds the open, and the stream for as long as it plays.
//   - item: the item to open.
//
// Returns:
//   - *decode.Decoded: the decoder, which the caller closes.
//   - error: why the source is unknown, the stream did not open, or its audio cannot be decoded.
func (o *Opener) Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error) {
	player, err := o.sources.Lookup(item.Source)
	if err != nil {
		return nil, err //nolint:wrapcheck // The registry's failure names the unknown source.
	}

	stream, err := player.Open.Open(ctx, item.Ref)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	if stream.Live != nil && o.recorder != nil {
		o.recorder.Record(ctx, item, stream.Live.Info)
	}

	in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: item.Format.SampleRate}

	decoded, err := decode.Open(ctx, in, o.external)
	if err != nil {
		return nil, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
	}

	decoded, err = o.ahead(ctx, stream, decoded)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	decoded.Live, decoded.Revision = stream.Live, player.Revision

	return decoded, nil
}

// Unavailable reports whether item's source found it cannot play. The controller passes over such
// an item, which sends no request.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the item's source has a warmer that knows the item is unavailable.
func (o *Opener) Unavailable(item *queue.Item) bool {
	player, err := o.sources.Lookup(item.Source)

	return err == nil && player.Warm != nil && player.Warm.Unavailable(item.Ref)
}

// ahead has a stream from anywhere but a local file decoded ahead of the audio thread, since the
// device must not wait on the network.
//
// A live stream redials when its connection ends. Any other remote stream waits for its first
// frames before it is returned, so it starts at once. A local file decodes as the device reads it,
// since the sink reads it ahead from the disk.
//
// Parameters:
//   - ctx: bounds the wait for the first frames, and the stream for as long as it plays.
//   - stream: the stream.
//   - decoded: the stream's decoder, which ahead takes over.
//
// Returns:
//   - *decode.Decoded: the decoder the device reads.
//   - error: ctx's error when it ended before the first frames, after the decoder is closed.
func (o *Opener) ahead(ctx context.Context, stream *audio.Stream, decoded *decode.Decoded) (*decode.Decoded, error) {
	feed := decode.Feed{Decoded: decoded, Stop: stream.Body}

	switch {
	case stream.Redial != nil:
		return decode.NewLive(ctx, feed, &redialer{redial: stream.Redial, external: o.external}), nil
	case stream.Path == "":
		return decode.NewBuffered(ctx, feed) //nolint:wrapcheck // The caller names the source.
	default:
		return decoded, nil
	}
}
