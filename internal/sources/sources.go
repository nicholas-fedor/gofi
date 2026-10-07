// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sources defines where music comes from. A [Source] opens a reference into a byte
// stream, and a [Registry] turns queue items into decoders for playback.
package sources

import (
	"context"
	"errors"
	"fmt"
	"io"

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

// Registry maps source names to sources and opens queue items for playback.
type Registry struct {
	sources map[string]Source
}

// ErrUnknownSource is returned for an item whose source is not registered.
var ErrUnknownSource = errors.New("unknown source")

var _ playback.Opener = (*Registry)(nil)

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sources: make(map[string]Source)}
}

// Open opens item through its source and decodes it.
func (r *Registry) Open(ctx context.Context, item *playback.Item) (*audio.Decoded, error) {
	src, ok := r.sources[item.Source]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, item.Source)
	}

	stream, err := src.Open(ctx, item.Ref)
	if err != nil {
		return nil, fmt.Errorf("%s source: %w", item.Source, err)
	}

	decoded, err := audio.Decode(ctx, stream.Body, audio.CodecForName(stream.Name))
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	return decoded, nil
}

// Register adds src under name, replacing any source with the same name.
func (r *Registry) Register(name string, src Source) {
	r.sources[name] = src
}
