// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control/mocks"
)

// TestQueueEdits covers queue add, remove, jump and move turning their arguments into the call
// to the running gofi.
func TestQueueEdits(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	track := filepath.Join(t.TempDir(), "a.flac")
	require.NoError(t, os.WriteFile(track, nil, 0o600))

	player.EXPECT().Add(mock.Anything, []string{track}).Return(nil).Once()
	player.EXPECT().Jump(mock.Anything, uint64(9)).Return(nil).Once()
	player.EXPECT().Remove(mock.Anything, uint64(10)).Return(nil).Once()
	player.EXPECT().Move(mock.Anything, uint64(11), -2).Return(nil).Once()
	player.EXPECT().Move(mock.Anything, uint64(11), 3).Return(nil).Once()

	require.NoError(t, addToQueue(ctx, player, []string{track}))
	require.NoError(t, jumpToEntry(ctx, player, "9"))
	require.NoError(t, removeEntry(ctx, player, "10"))
	require.NoError(t, moveEntry(ctx, player, "11", "-2"))
	require.NoError(t, moveEntry(ctx, player, "11", "+3"))
}

// TestQueueEditRefusals covers these failures:
//   - arguments that fail before any call is made.
//   - a server error passing through as it is.
//   - another failure getting the action that failed.
func TestQueueEditRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	server := &ipc.Error{Message: "remove from queue: queue entry not found", Code: ipc.CodeFailed}

	player.EXPECT().Remove(mock.Anything, uint64(3)).Return(server).Once()
	player.EXPECT().Move(mock.Anything, uint64(3), 1).Return(errWrite).Once()

	require.ErrorIs(t, addToQueue(ctx, player, []string{t.TempDir()}), errNoAudio)
	require.ErrorIs(t, jumpToEntry(ctx, player, "x"), errBadID)
	require.ErrorIs(t, removeEntry(ctx, player, "0"), errBadID)
	require.ErrorIs(t, moveEntry(ctx, player, "x", "1"), errBadID)
	require.ErrorIs(t, moveEntry(ctx, player, "4", "up"), errBadOffset)

	assert.Equal(t, server, removeEntry(ctx, player, "3"), "a server error is not wrapped again")
	require.EqualError(t, moveEntry(ctx, player, "3", "1"), "move in queue: write refused")
}

// TestListQueue covers the queue written from the state, and a failed status call naming what
// failed.
func TestListQueue(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Queue(mock.Anything).Return(designQueue(), nil).Once()
	player.EXPECT().Queue(mock.Anything).Return(remote.QueuePage{}, errWrite).Once()

	var out bytes.Buffer

	require.NoError(t, listQueue(ctx, player, &out))
	assert.Contains(t, out.String(), "▶ 10  untitled")

	require.EqualError(t, listQueue(ctx, player, &out), "queue: write refused")
}

// TestWriteQueue covers these cases:
//   - the current entry's marker.
//   - IDs aligned to the widest wherever it plays.
//   - a radio station reading live in place of a length.
//   - an empty queue.
func TestWriteQueue(t *testing.T) {
	t.Parallel()

	st := designQueue()

	var out bytes.Buffer
	require.NoError(t, writeQueue(&out, &st))
	assert.Equal(t, "   9  Angel · Massive Attack · Mezzanine  6:19\n▶ 10  untitled  1:02:05\n", out.String())

	live := designQueue()
	live.Entries = append(live.Entries, remote.Entry{Source: source.RadioKey, Title: "Groove Salad", ID: 11})
	out.Reset()
	require.NoError(t, writeQueue(&out, &live))
	assert.Contains(t, out.String(), "  11  Groove Salad  live\n")

	shuffled := designQueue()
	shuffled.Entries = append([]remote.Entry{{Source: "local", Title: "Late", ID: 100}}, shuffled.Entries...)
	out.Reset()
	require.NoError(t, writeQueue(&out, &shuffled))
	assert.Contains(t, out.String(), "    9  Angel", "the widest ID sets the width wherever it plays")

	empty := remote.QueuePage{}
	out.Reset()
	require.NoError(t, writeQueue(&out, &empty))
	assert.Equal(t, "the queue is empty\n", out.String())

	require.ErrorIs(t, writeQueue(failWriter{}, &st), errWrite)
	require.ErrorIs(t, writeQueue(failWriter{}, &empty), errWrite)
}

// TestParseID covers a valid ID and the values that are rejected.
func TestParseID(t *testing.T) {
	t.Parallel()

	id, err := parseID("12")
	require.NoError(t, err)
	assert.Equal(t, uint64(12), id)

	for _, arg := range []string{"0", "-1", "two"} {
		_, err = parseID(arg)
		require.ErrorIs(t, err, errBadID, arg)
	}
}

// TestParseOffset covers signed and unsigned offsets and the values that are rejected.
func TestParseOffset(t *testing.T) {
	t.Parallel()

	// tests lists each argument and the offset it gives.
	tests := []struct {
		arg  string
		want int
	}{
		{"2", 2},
		{"+2", 2},
		{"-1", -1},
		{"0", 0},
	}

	for _, tt := range tests {
		got, err := parseOffset(tt.arg)
		require.NoError(t, err, tt.arg)
		assert.Equal(t, tt.want, got, tt.arg)
	}

	for _, arg := range []string{"up", "1.5", "", "99999999999999999999"} {
		_, err := parseOffset(arg)
		require.ErrorIs(t, err, errBadOffset, arg)
	}
}
