// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Stream is an open media stream.
type Stream struct {
	// Body is the encoded audio. It implements io.Seeker when the stream can seek.
	Body io.ReadCloser
	// Name is a file name whose extension identifies the codec.
	Name string
}

// Source opens items by reference.
type Source interface {
	// Open returns the stream for ref. The caller closes it.
	Open(ctx context.Context, ref string) (*Stream, error)
}

// Registry maps source names to sources and opens queue items for playback. It is safe for
// concurrent use, so a server the user adds while gofi runs registers beside the controller's
// opens.
type Registry struct {
	// sources holds the sources by name.
	sources map[string]Source
	// ffmpeg decodes the formats gofi has no native decoder for, or nil.
	ffmpeg *audio.FFmpeg
	// mu guards sources and ffmpeg.
	mu sync.RWMutex
}

// ErrUnknownSource is returned for an item whose source is not registered.
var ErrUnknownSource = errors.New("unknown source")

var _ playback.Opener = (*Registry)(nil)

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sources: make(map[string]Source), ffmpeg: nil, mu: sync.RWMutex{}}
}

// Open opens item through its source and decodes it.
func (r *Registry) Open(ctx context.Context, item *playback.Item) (*audio.Decoded, error) {
	r.mu.RLock()

	src, ok := r.sources[item.Source]
	ff := r.ffmpeg
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, item.Source)
	}

	stream, err := src.Open(ctx, item.Ref)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	codec := audio.CodecForName(stream.Name)

	var decoded *audio.Decoded

	if codec == audio.CodecFFmpeg && ff != nil {
		decoded, err = ff.Decode(ctx, stream.Body)
	} else {
		decoded, err = audio.Decode(ctx, stream.Body, codec)
	}

	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return decoded, nil
}

// Register adds src under name, replacing any source with the same name.
func (r *Registry) Register(name string, src Source) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sources[name] = src
}

// UseFFmpeg decodes the formats gofi has no native decoder for, such as AAC and Opus, through
// ffmpeg. Without it, those items fail with [audio.ErrNeedsFFmpeg].
func (r *Registry) UseFFmpeg(ff *audio.FFmpeg) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.ffmpeg = ff
}
