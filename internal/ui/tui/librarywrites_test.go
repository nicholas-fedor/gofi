// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
)

// TestLibraryWrites covers the IPC server's keepers of the favorites and the history: every
// change that goes through tells the TUI once, a play the follower records too, and one that
// fails tells it nothing.
func TestLibraryWrites(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	ctx := t.Context()

	var sent []tea.Msg

	favs := favoriteWrites{Library: r.favs, send: func(msg tea.Msg) { sent = append(sent, msg) }}
	plays := historyWrites{Log: r.plays, send: func(msg tea.Msg) { sent = append(sent, msg) }}

	album := favorites.FromAlbum(&r.files.listing[0])

	added, err := favs.Add(ctx, &album)
	require.NoError(t, err)
	assert.True(t, added)

	removed, err := favs.Remove(ctx, album.Key())
	require.NoError(t, err)
	assert.True(t, removed)

	require.NoError(t, plays.Record(ctx, &history.Heard{
		Started: time.Now(), StreamTitle: "", Item: localTrack("Angel").Item(), Heard: 30 * time.Second,
	}))

	cleared, err := plays.Clear(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, cleared)

	assert.Equal(t, []tea.Msg{favoritesChangedMsg{}, favoritesChangedMsg{}, historyChangedMsg{}, historyChangedMsg{}},
		sent)

	_, err = favs.Add(ctx, &favorites.Favorite{Kind: favorites.KindAlbum})
	require.Error(t, err)

	require.NoError(t, r.db.Close())

	_, err = plays.Clear(ctx)
	require.Error(t, err)
	assert.Len(t, sent, 4, "a refused change tells nothing")
}
