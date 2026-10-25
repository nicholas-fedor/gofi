// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestMain runs the tests with the home and XDG directories in a temporary directory, so the
// music folders the indexer reads from ~ and the OS music folder never touch the user's own.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestOpen covers opening a local file as a seekable stream and the paths Open rejects.
func TestOpen(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "song.flac")
	require.NoError(t, os.WriteFile(file, []byte("data"), 0o600))

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	// tests lists the paths given to Open and the error each wraps, if any.
	tests := []struct {
		ctx     context.Context //nolint:containedctx // Test input.
		wantErr error
		name    string
		ref     string
	}{
		{name: "regular file", ref: file},
		{name: "relative path", ref: "song.flac", wantErr: ErrRelativePath},
		{name: "directory", ref: dir, wantErr: ErrNotRegular},
		{name: "missing", ref: filepath.Join(dir, "gone.flac"), wantErr: os.ErrNotExist},
		{name: "canceled", ref: file, ctx: canceled, wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.ctx
			if ctx == nil {
				ctx = t.Context()
			}

			stream, err := (&Source{}).Open(ctx, tt.ref)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, stream)

				return
			}

			require.NoError(t, err)

			defer stream.Body.Close()

			assert.Equal(t, codecs.ForName(file), stream.Codec)

			_, seekable := stream.Body.(io.Seeker)
			assert.True(t, seekable, "local files can seek")

			data, err := io.ReadAll(stream.Body)
			require.NoError(t, err)
			assert.Equal(t, "data", string(data))
		})
	}
}

// TestItem covers building a playback item from a path, titled by its base name.
func TestItem(t *testing.T) {
	t.Parallel()

	item := Item("/music/Air/Moon Safari/01 La femme d'argent.flac")
	assert.Equal(t, sources.LocalKey, item.Source)
	assert.Equal(t, "/music/Air/Moon Safari/01 La femme d'argent.flac", item.Ref)
	assert.Equal(t, "01 La femme d'argent.flac", item.Title)
}
