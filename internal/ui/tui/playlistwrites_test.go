// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// TestPlaylistWrites covers the IPC server's keeper of gofi's own playlists: every change that
// goes through tells the TUI once, and one that fails tells it nothing.
func TestPlaylistWrites(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	sent := 0
	w := playlistWrites{Library: ownTestLibrary(t), send: func(tea.Msg) { sent++ }}

	_, err := w.Create(ctx, "Focus")
	require.NoError(t, err)
	_, err = w.Add(ctx, "Focus", ownEntries())
	require.NoError(t, err)
	_, err = w.Move(ctx, "Focus", 0, 1)
	require.NoError(t, err)
	_, err = w.Remove(ctx, "Focus", []int{0})
	require.NoError(t, err)
	_, err = w.Rename(ctx, "Focus", "Deep Focus")
	require.NoError(t, err)
	_, err = w.Delete(ctx, "Deep Focus")
	require.NoError(t, err)
	assert.Equal(t, 6, sent)

	_, err = w.Delete(ctx, "Deep Focus")
	require.ErrorIs(t, err, playlists.ErrNoPlaylist)
	assert.Equal(t, 6, sent, "a refused change tells nothing")
}
