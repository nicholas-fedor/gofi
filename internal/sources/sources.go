// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/media"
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

// Registry maps source names to sources. It is safe for
// concurrent use, so a server the user adds while gofi runs registers beside the controller's
// opens.
type Registry struct {
	// sources holds the sources by name.
	sources map[string]Source
	// ffmpeg reports whether ffmpeg decodes the formats gofi has no native decoder for.
	ffmpeg bool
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

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{sources: make(map[string]Source), ffmpeg: false, mu: sync.RWMutex{}}
}

// Lookup returns the source registered under name.
//
// Parameters:
//   - name: the source's key.
//
// Returns:
//   - Source: the source.
//   - error: [ErrUnknownSource] for a name no source is registered under.
//
//nolint:ireturn // Sources register as the interface.
func (r *Registry) Lookup(name string) (Source, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	src, ok := r.sources[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, name)
	}

	return src, nil
}

// Register adds src under name, replacing any source with the same name. A source that is an
// [FFmpegUser] learns whether ffmpeg is installed.
func (r *Registry) Register(name string, src Source) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sources[name] = src

	if user, ok := src.(FFmpegUser); ok {
		user.UseFFmpeg(r.ffmpeg)
	}
}

// UseFFmpeg tells the sources that depend on it whether ffmpeg decodes the formats gofi has no
// native decoder for, such as AAC and Opus.
//
// Parameters:
//   - found: whether ffmpeg is installed.
func (r *Registry) UseFFmpeg(found bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.ffmpeg = found

	for _, src := range r.sources {
		if user, ok := src.(FFmpegUser); ok {
			user.UseFFmpeg(found)
		}
	}
}
