// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Source opens items by reference.
type Source interface {
	// Open returns the stream for ref. The caller closes it.
	Open(ctx context.Context, ref string) (*media.Stream, error)
}

// FFmpegUser is a source whose streams depend on whether ffmpeg is installed, such as a server
// that sends the formats only ffmpeg decodes as they are, and transcodes them otherwise. The
// registry tells it as it registers, and again whenever ffmpeg is set.
type FFmpegUser interface {
	// UseFFmpeg says whether ffmpeg decodes the formats gofi has no native decoder for.
	UseFFmpeg(found bool)
}

// Registry maps source names to sources and opens queue items for playback. It is safe for
// concurrent use, so a server the user adds while gofi runs registers beside the controller's
// opens.
type Registry struct {
	// sources holds the sources by name.
	sources map[string]Source
	// ffmpeg decodes the formats gofi has no native decoder for, or nil.
	ffmpeg *ffmpeg.Decoder
	// mu guards sources and ffmpeg.
	mu sync.RWMutex
}

// ErrUnknownSource is returned for an item whose source is not registered.
var ErrUnknownSource = errors.New("unknown source")

// ErrSignIn is matched by every failure that signing in to a source again fixes, such as
// credentials missing from the secrets store, credentials the service refuses, or a sign-in the
// service revoked. Sources wrap such failures with it, so callers tell them apart with
// [errors.Is] whatever the source's kind.
var ErrSignIn = errors.New("sign in again")

var _ playback.Opener = (*Registry)(nil)

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sources: make(map[string]Source), ffmpeg: nil, mu: sync.RWMutex{}}
}

// Open opens item through its source and decodes it. A live stream, such as an internet radio
// station's, redials when its connection ends and plays silence meanwhile.
func (r *Registry) Open(ctx context.Context, item *playback.Item) (*decode.Decoded, error) {
	src, ff, err := r.lookup(item.Source)
	if err != nil {
		return nil, err
	}

	stream, err := src.Open(ctx, item.Ref)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	in := decode.Input{Body: stream.Body, Path: stream.Path, Codec: stream.Codec, Rate: item.Format.SampleRate}

	decoded, err := decode.Open(ctx, in, external(ff))
	if err != nil {
		return nil, err //nolint:wrapcheck // The decoder's failure says it failed to decode.
	}

	if stream.Redial == nil {
		return decoded, nil
	}

	// A live stream outlasts its connections: it redials when one ends.
	feed := decode.Feed{Decoded: decoded, Stop: stream.Body}

	return decode.NewLive(ctx, feed, &redialer{redial: stream.Redial, ff: ff}), nil
}

// Register adds src under name, replacing any source with the same name. A source that is an
// [FFmpegUser] learns whether ffmpeg is installed.
func (r *Registry) Register(name string, src Source) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sources[name] = src

	if user, ok := src.(FFmpegUser); ok {
		user.UseFFmpeg(r.ffmpeg != nil)
	}
}

// UseFFmpeg decodes the formats gofi has no native decoder for, such as AAC and Opus, through
// ffmpeg. Without it, those items fail with [decode.ErrNeedsFFmpeg].
func (r *Registry) UseFFmpeg(ff *ffmpeg.Decoder) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.ffmpeg = ff

	for _, src := range r.sources {
		if user, ok := src.(FFmpegUser); ok {
			user.UseFFmpeg(ff != nil)
		}
	}
}

// lookup returns the source named name and the ffmpeg decoder.
//
// Parameters:
//   - name: the source name.
//
// Returns:
//   - Source: the source.
//   - *ffmpeg.Decoder: the ffmpeg decoder, or nil.
//   - error: [ErrUnknownSource].
//
//nolint:ireturn // Sources register as the interface.
func (r *Registry) lookup(name string) (Source, *ffmpeg.Decoder, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	src, ok := r.sources[name]
	if !ok {
		return nil, nil, fmt.Errorf("%w: %q", ErrUnknownSource, name)
	}

	return src, r.ffmpeg, nil
}

// external returns ffmpeg as the decoder of the formats gofi has no native decoder for, or nil
// without it.
//
// Parameters:
//   - ff: ffmpeg, or nil.
//
// Returns:
//   - decode.Decoder: ff, or nil.
//
//nolint:ireturn // A missing ffmpeg is a nil interface, not a nil pointer in one.
func external(ff *ffmpeg.Decoder) decode.Decoder {
	if ff == nil {
		return nil
	}

	return ff
}
