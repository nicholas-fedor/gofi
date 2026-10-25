// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// ffmpegUser is a source that records what the registry tells it of ffmpeg.
type ffmpegUser struct {
	// told is each thing the registry said, in order.
	told []bool
}

// errNoStream is the failure of a source that opens nothing.
var errNoStream = errors.New("no stream")

// Open opens nothing.
//
// Returns:
//   - *Stream: nil.
//   - error: always errNoStream.
func (*ffmpegUser) Open(context.Context, string) (*media.Stream, error) {
	return nil, errNoStream
}

// UseFFmpeg records what the registry said.
//
// Parameters:
//   - found: whether ffmpeg is installed.
func (u *ffmpegUser) UseFFmpeg(found bool) {
	u.told = append(u.told, found)
}

// TestRegistryTellsFFmpegUsers covers a source that depends on ffmpeg learning whether it is
// installed: as it registers, before ffmpeg is set and after, and whenever ffmpeg is set again.
func TestRegistryTellsFFmpegUsers(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	early, late := &ffmpegUser{told: nil}, &ffmpegUser{told: nil}

	registry.Register("early", early)
	registry.UseFFmpeg(new(ffmpeg.Decoder))
	registry.Register("late", late)
	registry.UseFFmpeg(nil)

	assert.Equal(t, []bool{false, true, false}, early.told)
	assert.Equal(t, []bool{true, false}, late.told)
}
