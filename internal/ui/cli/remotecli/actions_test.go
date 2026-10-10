// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli/mocks"
)

// TestActionsCallTheRemote covers each action turning its arguments into the remote call,
// reading the state first where an argument is relative.
func TestActionsCallTheRemote(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	remote := mocks.NewMockRemote(t)
	track := filepath.Join(t.TempDir(), "a.flac")
	require.NoError(t, os.WriteFile(track, nil, 0o600))

	st := designStatus()
	remote.EXPECT().Status(mock.Anything).Return(st, nil).Times(3)
	remote.EXPECT().Resume(mock.Anything).Return(nil).Once()
	remote.EXPECT().Play(mock.Anything, []string{track}, 0).Return(nil).Once()
	remote.EXPECT().Add(mock.Anything, []string{track}).Return(nil).Once()
	remote.EXPECT().Jump(mock.Anything, uint64(9)).Return(nil).Once()
	remote.EXPECT().Remove(mock.Anything, uint64(10)).Return(nil).Once()
	remote.EXPECT().Move(mock.Anything, uint64(11), -2).Return(nil).Once()
	remote.EXPECT().Move(mock.Anything, uint64(11), 3).Return(nil).Once()
	remote.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once()
	remote.EXPECT().Seek(mock.Anything, 51*time.Second).Return(nil).Once()
	remote.EXPECT().SetVolume(mock.Anything, mock.MatchedBy(func(v float64) bool {
		return v > 0.749 && v < 0.751
	})).Return(nil).Once()
	remote.EXPECT().SetShuffle(mock.Anything, false).Return(nil).Twice()
	remote.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
	remote.EXPECT().PlayStation(mock.Anything, "Groove Salad").Return(nil).Once()

	links := []string{"https://youtu.be/dQw4w9WgXcQ", "HTTPS://music.youtube.com/playlist?list=OLAK5uy_x"}
	remote.EXPECT().PlayLinks(mock.Anything, links).Return(nil).Once()

	require.NoError(t, Play(ctx, remote, nil))
	require.NoError(t, Play(ctx, remote, []string{track}))
	require.NoError(t, Play(ctx, remote, links), "links go to the running gofi as they are")
	require.NoError(t, Add(ctx, remote, []string{track}))
	require.NoError(t, Jump(ctx, remote, "9"))
	require.NoError(t, Remove(ctx, remote, "10"))
	require.NoError(t, Move(ctx, remote, "11", "-2"))
	require.NoError(t, Move(ctx, remote, "11", "+3"))
	require.NoError(t, Repeat(ctx, remote, "one"))
	require.NoError(t, Seek(ctx, remote, "-10s"))
	require.NoError(t, Volume(ctx, remote, "+5"))
	require.NoError(t, Shuffle(ctx, remote, nil), "no argument flips shuffle, which is on")
	require.NoError(t, Shuffle(ctx, remote, []string{"off"}))
	require.NoError(t, Shuffle(ctx, remote, []string{"on"}))
	require.NoError(t, PlayStation(ctx, remote, "Groove Salad"))
}

// TestActionsRejectArguments covers arguments that fail before any call is made.
func TestActionsRejectArguments(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	remote := mocks.NewMockRemote(t)
	remote.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Twice()

	require.ErrorIs(t, Play(ctx, remote, []string{t.TempDir()}), ErrNoAudio)
	require.ErrorIs(t, Play(ctx, remote, []string{"https://youtu.be/dQw4w9WgXcQ", t.TempDir()}), ErrMixedArgs)
	require.ErrorIs(t, Add(ctx, remote, []string{t.TempDir()}), ErrNoAudio)
	require.ErrorIs(t, Jump(ctx, remote, "x"), ErrBadID)
	require.ErrorIs(t, Remove(ctx, remote, "0"), ErrBadID)
	require.ErrorIs(t, Move(ctx, remote, "x", "1"), ErrBadID)
	require.ErrorIs(t, Move(ctx, remote, "4", "up"), ErrBadOffset)
	require.ErrorIs(t, Repeat(ctx, remote, "twice"), ipc.ErrUnknownRepeat)
	require.ErrorIs(t, Seek(ctx, remote, "soon"), ErrBadPosition)
	require.ErrorIs(t, Volume(ctx, remote, "loud"), ErrBadVolume)
	require.ErrorIs(t, Shuffle(ctx, remote, []string{"maybe"}), ErrBadShuffle)
}

// TestActionErrors covers server errors passing through as they are, and other failures
// getting the action that failed.
func TestActionErrors(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	remote := mocks.NewMockRemote(t)
	server := &ipc.Error{Message: "remove from queue: queue entry not found", Code: ipc.CodeFailed}

	remote.EXPECT().Remove(mock.Anything, uint64(3)).Return(server).Once()
	remote.EXPECT().Move(mock.Anything, uint64(3), 1).Return(errWrite).Once()
	remote.EXPECT().Resume(mock.Anything).Return(errWrite).Once()
	remote.EXPECT().Status(mock.Anything).Return(ipc.Status{}, errWrite).Times(3)

	assert.Equal(t, server, Remove(ctx, remote, "3"), "a server error is not wrapped again")
	require.EqualError(t, Move(ctx, remote, "3", "1"), "move in queue: write refused")
	require.EqualError(t, Play(ctx, remote, nil), "resume: write refused")
	require.EqualError(t, Seek(ctx, remote, "1:00"), "seek: write refused")
	require.EqualError(t, Volume(ctx, remote, "50"), "volume: write refused")
	require.EqualError(t, Shuffle(ctx, remote, nil), "shuffle: write refused")
}

// TestListings covers queue, status and status as JSON writing the state, and a failed status
// call naming what failed.
func TestListings(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	remote := mocks.NewMockRemote(t)
	remote.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Times(3)
	remote.EXPECT().Status(mock.Anything).Return(ipc.Status{}, errWrite).Times(3)

	var out bytes.Buffer

	require.NoError(t, Queue(ctx, remote, &out))
	require.NoError(t, Status(ctx, remote, &out))
	require.NoError(t, StatusJSON(ctx, remote, &out))
	assert.Contains(t, out.String(), "▶ 10  untitled")
	assert.Contains(t, out.String(), "paused  untitled")
	assert.Contains(t, out.String(), `"current":10`)

	require.EqualError(t, Queue(ctx, remote, &out), "queue: write refused")
	require.EqualError(t, Status(ctx, remote, &out), "status: write refused")
	require.EqualError(t, StatusJSON(ctx, remote, &out), "status: write refused")
}
