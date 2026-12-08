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

// TestRename covers renaming a playlist, which is reported with the name passed in, cleaned. It
// also covers a name nothing has.
func TestRename(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))

	out.Reset()
	require.NoError(t, renamePlaylist(ctx, &out, data, "mix ", "Mix 2"))
	assert.Equal(t, "Renamed mix to Mix 2.\n", out.String())

	require.ErrorIs(t, renamePlaylist(ctx, &out, data, "Other", "Mix 3"), playlists.ErrNoPlaylist)
}
