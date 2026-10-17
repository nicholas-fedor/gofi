// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestEditAlone covers the changes without a running gofi: creating, adding the saved queue's
// current item and every item it holds, with the station left out, removing a position named
// twice, which removes one entry, moving and renaming, each reported, and the database left as
// the reports say.
func TestEditAlone(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	saveQueue(t, data, 1, song("A"), song("B"), fip(), song("C"))

	require.NoError(t, Create(ctx, &out, data, "Road  Trip"))
	require.NoError(t, Add(ctx, &out, data, "road trip", playlists.PickCurrent))
	require.NoError(t, Add(ctx, &out, data, "Road Trip", playlists.PickQueue))
	require.NoError(t, Remove(ctx, &out, data, "Road Trip", []int{1, 1}))
	require.NoError(t, Move(ctx, &out, data, "Road Trip", 3, 1))
	require.NoError(t, Rename(ctx, &out, data, "road trip", "Night Drive"))

	assert.Equal(t, "Created Road Trip.\n"+
		"Added 1 track to Road Trip. It holds 1 track.\n"+
		"Added 3 tracks to Road Trip, leaving out 1 radio station. It holds 4 tracks.\n"+
		"Removed 1 entry from Road Trip. It holds 3 tracks.\n"+
		"Moved entry 3 of Road Trip to 1.\n"+
		"Renamed road trip to Night Drive.\n", out.String())

	lib := playlists.NewLibrary(readOnly(t, data).Store)

	playlist, err := lib.Find(ctx, "Night Drive")
	require.NoError(t, err)

	page, err := lib.Entries(ctx, playlist.ID, sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	got := make([]string, 0, len(page.Items))
	for i := range page.Items {
		got = append(got, page.Items[i].Item.Title)
	}

	assert.Equal(t, []string{"C", "A", "B"}, got)
}

// TestEditAloneRefusals covers the refusals without a running gofi: an add with nothing saved
// as playing, a station alone, a name nothing has, and a name taken.
func TestEditAloneRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	saveQueue(t, data, -1, fip())

	require.NoError(t, Create(ctx, &out, data, "Mix"))
	require.ErrorIs(t, Create(ctx, &out, data, "MIX"), playlists.ErrExists)
	require.ErrorIs(t, Add(ctx, &out, data, "Mix", playlists.PickCurrent), playlists.ErrNothingPlaying)
	require.ErrorIs(t, Add(ctx, &out, data, "Mix", playlists.PickQueue), playlists.ErrNotKept)
	require.ErrorIs(t, Remove(ctx, &out, data, "Mix", []int{1}), playlists.ErrNoEntry)
	require.ErrorIs(t, Move(ctx, &out, data, "Other", 1, 2), playlists.ErrNoPlaylist)
	require.ErrorIs(t, Rename(ctx, &out, data, "Other", "Mix 2"), playlists.ErrNoPlaylist)
}

// TestEditRunning covers the changes while gofi runs: they go through the running gofi, which
// adds the items of its own queue, and its refusals come back with their messages. The database
// shows each change alongside it.
func TestEditRunning(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	ctrl := ipcmocks.NewMockController(t)
	sess := ipctest.ServePlaylists(t, data, ipcmocks.NewMockKeeper(t), ctrl)

	var out bytes.Buffer

	st := playback.State{
		Queue: []playback.Entry{{Item: song("A"), ID: 1}, {Item: song("B"), ID: 2}}, Current: 2,
		Status: playback.StatusPlaying,
	}
	ctrl.EXPECT().State(mock.Anything).Return(st, nil).Twice()

	require.NoError(t, Create(ctx, &out, data, "Mix"))
	require.NoError(t, Add(ctx, &out, data, "Mix", playlists.PickCurrent))
	require.NoError(t, Add(ctx, &out, data, "Mix", playlists.PickQueue))
	require.NoError(t, Move(ctx, &out, data, "Mix", 1, 3))
	require.NoError(t, Remove(ctx, &out, data, "Mix", []int{1, 2}))
	require.NoError(t, Rename(ctx, &out, data, "Mix", "Mix 2"))
	require.ErrorContains(t, Create(ctx, &out, data, "mix 2"), "a playlist with that name already exists")

	assert.Contains(t, out.String(), "Added 2 tracks to Mix. It holds 3 tracks.\n")
	assert.Contains(t, out.String(), "Removed 2 entries from Mix. It holds 1 track.\n")

	playlist, err := playlists.NewLibrary(sess.Store).Find(ctx, "Mix 2")
	require.NoError(t, err)
	assert.Equal(t, 1, playlist.Count)
}

// TestWriteFails covers a report that cannot be written, which fails the command.
func TestWriteFails(t *testing.T) {
	t.Parallel()

	require.Error(t, Create(t.Context(), failingWriter{}, t.TempDir(), "Mix"))
}
