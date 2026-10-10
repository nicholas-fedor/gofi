// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestTrackAt covers finding an indexed track by its path, with the format the scan read from
// its header, and reporting a path the index does not hold.
func TestTrackAt(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	scan(t, db, root)

	want := byTitle(t, db, "Teardrop")

	found, err := TrackAt(t.Context(), db, want.Path)
	require.NoError(t, err)
	assert.Equal(t, want, found)
	assert.Equal(t, playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100}, found.Format())

	_, err = TrackAt(t.Context(), db, filepath.Join(root, "missing.flac"))
	require.ErrorIs(t, err, ErrNoTrack)
}
