// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// TestCreate covers these cases:
//   - creating a playlist, whose name is cleaned.
//   - a name taken in another case.
//   - a report that cannot be written, which fails the command.
func TestCreate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, createPlaylist(ctx, &out, data, "Road  Trip"))
	assert.Equal(t, "Created Road Trip.\n", out.String())

	require.ErrorIs(t, createPlaylist(ctx, &out, data, "ROAD TRIP"), playlists.ErrExists)
	require.ErrorIs(t, createPlaylist(ctx, failingWriter{}, t.TempDir(), "Mix"), errFull)
}
