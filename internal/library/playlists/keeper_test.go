// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestKeeper covers the keeper of gofi's own playlists for the commands: every change that goes
// through tells of itself once, and one that fails tells nothing.
func TestKeeper(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	sent := 0
	k := NewKeeper(testLibrary(t), func() { sent++ })

	_, err := k.Create(ctx, "Focus")
	require.NoError(t, err)
	_, err = k.Add(ctx, "Focus", []playback.Item{song("Angel"), song("Teardrop")})
	require.NoError(t, err)
	_, err = k.Move(ctx, "Focus", 0, 1)
	require.NoError(t, err)
	_, err = k.Remove(ctx, "Focus", []int{0})
	require.NoError(t, err)
	_, err = k.Rename(ctx, "Focus", "Deep Focus")
	require.NoError(t, err)
	_, err = k.Delete(ctx, "Deep Focus")
	require.NoError(t, err)
	assert.Equal(t, 6, sent)

	_, err = k.Delete(ctx, "Deep Focus")
	require.ErrorIs(t, err, ErrNoPlaylist)
	assert.Equal(t, 6, sent, "a refused change tells nothing")
}
