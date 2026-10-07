// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

var errOffline = errors.New("offline")

type failingSource struct{}

func (failingSource) Open(context.Context, string) (*sources.Stream, error) {
	return nil, errOffline
}

func fixture(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("..", "audio", "testdata", name))
	require.NoError(t, err)

	return path
}

func TestRegistryOpen(t *testing.T) {
	t.Parallel()

	reg := sources.NewRegistry()
	reg.Register(local.Name, &local.Source{})
	reg.Register("remote", failingSource{})

	t.Run("decodes a local file", func(t *testing.T) {
		t.Parallel()

		dec, err := reg.Open(t.Context(), new(local.Item(fixture(t, "s16-44k-stereo.flac"))))
		require.NoError(t, err)

		defer dec.Stream.Close()

		assert.Equal(t, audio.CodecFLAC, dec.Codec)
		assert.True(t, dec.Seekable)
	})

	t.Run("unknown source", func(t *testing.T) {
		t.Parallel()

		_, err := reg.Open(t.Context(), &playback.Item{Source: "nowhere", Ref: "x"})
		require.ErrorIs(t, err, sources.ErrUnknownSource)
	})

	t.Run("source error", func(t *testing.T) {
		t.Parallel()

		_, err := reg.Open(t.Context(), &playback.Item{Source: "remote", Ref: "x"})
		require.ErrorIs(t, err, errOffline)
	})

	t.Run("decode error", func(t *testing.T) {
		t.Parallel()

		_, err := reg.Open(t.Context(), new(local.Item(fixture(t, "not-audio.mp3"))))
		require.Error(t, err)
	})

	t.Run("unsupported codec", func(t *testing.T) {
		t.Parallel()

		_, err := reg.Open(t.Context(), new(local.Item(fixture(t, "generate.sh"))))
		require.ErrorIs(t, err, audio.ErrUnsupportedCodec)
	})
}
