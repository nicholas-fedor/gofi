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

// TestSpec covers the playlist asks. They open the New and Rename playlist dialogs, and the
// question before a playlist is deleted with its details. While gofi keeps no playlists, they open
// no dialog. The spec leaves any other message.
func TestSpec(t *testing.T) {
	t.Parallel()

	rt := &dialog.Runtime{}
	spec := Spec(&fakeLibrary{})

	opened, _, ok := spec.Open(rt, ask.NewPlaylistMsg{Then: nil})
	require.True(t, ok)
	created, isName := opened.(*nameDialog)
	require.True(t, isName)
	assert.Equal(t, newTitle, created.Title)

	opened, _, ok = spec.Open(rt, ask.RenamePlaylistMsg{Name: "Late Night"})
	require.True(t, ok)
	renamed, isName := opened.(*nameDialog)
	require.True(t, isName)
	assert.Equal(t, "Late Night", renamed.Input.Text())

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

// TestSpecSourceChanges covers the dialogs of a playlist its source changes. Those are a rename and
// the question before a delete, both of which open even while gofi keeps no playlists. The save of
// the rename goes to the rename the ask gives.
func TestSpecSourceChanges(t *testing.T) {
	t.Parallel()

	var renamed []string

	msg := ask.RenamePlaylistMsg{
		Rename: func(_ context.Context, name string) error {
			renamed = append(renamed, name)

			return nil
		},
		Name: "Night",
	}

	opened, _, ok := Spec(nil).Open(&dialog.Runtime{}, msg)
	require.True(t, ok)

	named, isName := opened.(*nameDialog)
	require.True(t, isName, "the dialog opens without gofi's playlists")
	assert.Equal(t, "Night", named.Input.Text())

	require.NoError(t, named.deps.Save(t.Context(), "Day"))
	assert.Equal(t, []string{"Day"}, renamed)

	var made []string

	opened, _, ok = Spec(nil).Open(&dialog.Runtime{}, ask.NewPlaylistMsg{
		Create: func(_ context.Context, name string) error {
			made = append(made, name)

			return nil
		},
		Then: nil,
	})
	require.True(t, ok)

	created, isName := opened.(*nameDialog)
	require.True(t, isName, "the New playlist dialog opens without gofi's playlists")
	require.NoError(t, created.deps.Save(t.Context(), "Road"))
	assert.Equal(t, []string{"Road"}, made)

	opened, _, ok = Spec(nil).Open(&dialog.Runtime{}, ask.DeletePlaylistMsg{Delete: nil, Title: "Night", Details: ""})
	require.True(t, ok)
	assert.NotNil(t, opened, "the question deletes as its ask says")
}

// TestWrapped covers an error named with what failed, and no error left as none.
func TestWrapped(t *testing.T) {
	t.Parallel()

	require.NoError(t, wrapped("rename playlist", nil))
	require.ErrorIs(t, wrapped("rename playlist", playlists.ErrExists), playlists.ErrExists)
}
