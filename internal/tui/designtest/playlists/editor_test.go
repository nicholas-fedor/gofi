// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestPlaylistEditor covers the fake editor recording each change in order, entries named by their
// track and copy, and Err failing every change after it is set.
func TestPlaylistEditor(t *testing.T) {
	t.Parallel()

	editor := &PlaylistEditor{Err: nil, Edits: nil}
	ctx := t.Context()
	first := catalog.PlaylistEntry{Track: "t1", Copy: 0}

	created, err := editor.CreatePlaylist(ctx, "Road", []string{"t1", "t2"})
	require.NoError(t, err)
	assert.Equal(t, 2, created.Count)
	require.NoError(t, editor.RenamePlaylist(ctx, "pl", "Day"))
	require.NoError(t, editor.AddToPlaylist(ctx, "pl", []string{"t3"}))
	require.NoError(t, editor.RemoveFromPlaylist(ctx, "pl", []catalog.PlaylistEntry{first, {Track: "t1", Copy: 1}}))
	require.NoError(t, editor.MoveInPlaylist(ctx, "pl", first, nil))
	require.NoError(t, editor.MoveInPlaylist(ctx, "pl", first, &catalog.PlaylistEntry{Track: "t2", Copy: 0}))
	require.NoError(t, editor.DeletePlaylist(ctx, "pl"))

	assert.Equal(t, []string{
		"create Road t1,t2", "rename pl Day", "add pl t3", "remove pl t1@0,t1@1", "move pl t1@0 first",
		"move pl t1@0 after t2@0", "delete pl",
	}, editor.Edits)

	editor.Err = errors.New("refused")

	_, err = editor.CreatePlaylist(ctx, "Road", nil)
	require.Error(t, err)
	require.Error(t, editor.DeletePlaylist(ctx, "pl"))
}
