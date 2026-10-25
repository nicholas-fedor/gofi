// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Sources look up the source registered under a key, as the source registry does.
type Sources interface {
	// Lookup returns the source registered under key.
	Lookup(key string) (sources.Source, error)
}

// Opener opens the controller's items through their sources and decodes them, as the
// controller's [playback.Opener].
type Opener struct {
	// sources look the items' sources up.
	sources Sources
	// external decodes the formats gofi has no native decoder for, or is nil.
	external decode.Decoder
}

var _ playback.Opener = (*Opener)(nil)

// New returns an opener of the items of srcs, decoding through ff where gofi has no native
// decoder.
//
// Parameters:
//   - srcs: the registered sources.
//   - ff: ffmpeg, or nil when it is not installed.
//
// Returns:
//   - *Opener: the opener.
func New(srcs Sources, ff *ffmpeg.Decoder) *Opener {
	o := &Opener{sources: srcs, external: nil}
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
//   - bool: whether the source is a [Seeker].
func (o *Opener) CanOpenAt(item *playback.Item) bool {
	src, err := o.sources.Lookup(item.Source)
	if err != nil {
		return false
	}

	_, ok := src.(sources.Seeker)

	return ok
}

// Open opens item through its source and decodes it. A live stream, such as an internet radio
// station's, redials when its connection ends and plays silence meanwhile.
func (o *Opener) Open(ctx context.Context, item *playback.Item) (*decode.Decoded, error) {
	src, err := o.sources.Lookup(item.Source)
	if err != nil {
		return nil, err //nolint:wrapcheck // The registry's failure names the unknown source.
	}

	stream, err := src.Open(ctx, item.Ref)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: item.Format.SampleRate}

	decoded, err := decode.Open(ctx, in, o.external)
	if err != nil {
		return nil, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
	}

	if stream.Redial == nil {
		return decoded, nil
	}

	// A live stream outlasts its connections: it redials when one ends.
	feed := decode.Feed{Decoded: decoded, Stop: stream.Body}

	return decode.NewLive(ctx, feed, &redialer{redial: stream.Redial, external: o.external}), nil
}

// Unavailable reports whether item's source found it cannot play, as a [sources.Warmer] reports it, so
// the controller passes over it. It sends no request.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the item's source is a Warmer that knows the item is unavailable.
func (o *Opener) Unavailable(item *playback.Item) bool {
	src, err := o.sources.Lookup(item.Source)
	if err != nil {
		return false
	}

	warmer, ok := src.(sources.Warmer)

	return ok && warmer.Unavailable(item.Ref)
}
