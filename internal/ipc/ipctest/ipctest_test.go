// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipctest

import (
	"net/http"
	"os"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	managermocks "github.com/nicholas-fedor/gofi/internal/accounts/manager/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestServe covers the played gofi holding the instance lock, so no command takes the lock to
// change the database itself. It also covers the played gofi answering on the data directory's
// socket through the picker it was given.
func TestServe(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	picker := managermocks.NewMockPicker(t)
	picker.EXPECT().SetInSearch(mock.Anything, "local", false).Return("local", nil).Once()

	sess := ServeSearch(t, data, picker)

	_, err := session.Open(t.Context(), data)
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)

	client, err := ipc.Dial(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, client.Close()) })

	shown, err := manager.Remote{Client: client}.SetInSearch(t.Context(), "local", false)
	require.NoError(t, err)
	assert.Equal(t, "local", shown)
}

// TestServePodcasts covers the played gofi with the podcast methods: a refresh reaches the
// podcasts of the instance's own database, which hold none yet.
func TestServePodcasts(t *testing.T) {
	t.Parallel()

	sess := ServePodcasts(t, t.TempDir(), remotemocks.NewMockController(t), http.DefaultClient)

	client, err := ipc.Dial(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, client.Close()) })

	refreshed, err := podcasts.Remote{Client: client}.Refresh(t.Context(), "")
	require.NoError(t, err)
	assert.Empty(t, refreshed)
}
