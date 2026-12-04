// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// errOffline is the error failingSource returns.
var errOffline = errors.New("offline")

// failingSource is a source whose every Open fails, like a remote server that is down.
type failingSource struct{}

// Open always fails as offline.
func (failingSource) Open(context.Context, string) (*audio.Stream, error) {
	return nil, errOffline
}

// fixture returns the absolute path of the named file in the audio package's testdata.
func fixture(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("..", "..", "audio", "testdata", name))
	require.NoError(t, err)

	return path
}

// TestOpenerOpen covers resolving an item to its registered source and decoding it. It also
// covers the errors for an unknown source, a failing source, undecodable data and an unsupported
// codec.
func TestOpenerOpen(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	reg.Register(source.LocalKey, source.Player{Open: &local.Source{}})
	reg.Register("remote", source.Player{Open: failingSource{}})

	t.Run("decodes a local file", func(t *testing.T) {
		t.Parallel()

		dec, err := open.New(reg, nil, nil).Open(t.Context(), new(queue.ItemOf(local.FileTrack(fixture(t, "s16-44k-stereo.flac")))))
		require.NoError(t, err)

		defer dec.Stream.Close()

		assert.EqualValues(t, 44100, dec.Format.SampleRate, "the FLAC fixture decodes at its own rate")
		assert.True(t, dec.Seekable)
	})

	t.Run("unknown source", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "nowhere", Ref: "x"})
		require.EqualError(t, err, "unknown source: \"nowhere\"")
	})

	t.Run("source error", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "x"})
		require.ErrorIs(t, err, errOffline)
	})

	t.Run("decode error", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), new(queue.ItemOf(local.FileTrack(fixture(t, "not-audio.mp3")))))
		require.Error(t, err)
	})

	t.Run("unsupported codec", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), new(queue.ItemOf(local.FileTrack(fixture(t, "generate.sh")))))
		require.ErrorIs(t, err, decode.ErrUnsupportedCodec)
	})
}

// TestOpenerRegisterWhileOpening covers a source registering while items open, as a server the
// user adds while gofi plays does. The race detector checks it. The new source opens once it is
// registered.
func TestOpenerRegisterWhileOpening(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	done := make(chan struct{})

	go func() {
		defer close(done)

		for range 100 {
			_, _ = open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "x"})
		}
	}()

	for range 100 {
		reg.Register("remote", source.Player{Open: failingSource{}})
	}

	<-done

	_, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "x"})
	require.ErrorIs(t, err, errOffline)
}

// TestOpenerOpenFFmpeg covers a format only ffmpeg decodes opening through ffmpeg once the
// registry has it, and failing with a clear error before.
func TestOpenerOpenFFmpeg(t *testing.T) {
	t.Parallel()

	item := queue.ItemOf(local.FileTrack(fixture(t, "aac-44k.m4a")))

	registry := source.NewRegistry()
	registry.Register(source.LocalKey, source.Player{Open: &local.Source{}})

	_, err := open.New(registry, nil, nil).Open(t.Context(), &item)
	require.ErrorIs(t, err, decode.ErrNeedsFFmpeg)

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	decoded, err := open.New(registry, ff, nil).Open(t.Context(), &item)
	require.NoError(t, err)
	assert.True(t, decoded.Seekable)
	require.NoError(t, decoded.Stream.Close())
}
