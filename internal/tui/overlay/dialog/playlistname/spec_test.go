// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// fakeLibrary keeps no playlists, and creates and renames each one it is asked to.
type fakeLibrary struct{}

// The fake serves as gofi's own playlists.
var _ Library = (*fakeLibrary)(nil)

// Create returns the playlist named name.
//
// Parameters:
//   - _: unused.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist.
//   - error: always nil.
func (*fakeLibrary) Create(_ context.Context, name string) (playlists.Playlist, error) {
	return playlists.Playlist{Name: name}, nil
}

// Rename returns the playlist renamed newName.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//   - newName: the playlist's new name.
//
// Returns:
//   - playlists.Playlist: the playlist.
//   - error: always nil.
func (*fakeLibrary) Rename(_ context.Context, _, newName string) (playlists.Playlist, error) {
	return playlists.Playlist{Name: newName}, nil
}

// TestSpec covers the playlist asks: the New and Rename playlist dialogs, the question before a
// playlist is deleted with its details, no dialog while gofi keeps no playlists, and any other
// message, which the spec leaves.
func TestSpec(t *testing.T) {
	t.Parallel()

	rt := &dialog.Runtime{}
	spec := Spec(&fakeLibrary{})

	opened, _, ok := spec.Open(rt, ask.NewPlaylistMsg{Then: nil})
	require.True(t, ok)
	created, isName := opened.(*Dialog)
	require.True(t, isName)
	assert.Equal(t, newTitle, created.entry.Title)

	opened, _, ok = spec.Open(rt, ask.RenamePlaylistMsg{Name: "Late Night"})
	require.True(t, ok)
	renamed, isName := opened.(*Dialog)
	require.True(t, isName)
	assert.Equal(t, "Late Night", renamed.entry.Input.Text())

	opened, _, ok = spec.Open(rt, ask.DeletePlaylistMsg{Delete: nil, Title: "Late Night", Details: "3 tracks · 9 min"})
	require.True(t, ok)

	question, isPanel := opened.(confirm.Panel)
	require.True(t, isPanel)
	assert.Equal(t, "Delete Late Night", designtest.Title(t, question))
	assert.Equal(t, "3 tracks · 9 min", designtest.Rows(t, question)[0])

	opened, _, ok = Spec(nil).Open(rt, ask.RenamePlaylistMsg{Name: "Late Night"})
	assert.True(t, ok, "the ask is taken")
	assert.Nil(t, opened, "gofi keeps no playlists to rename")

	_, _, ok = spec.Open(rt, tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestWrapped covers an error named with what failed, and no error left as none.
func TestWrapped(t *testing.T) {
	t.Parallel()

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
}
