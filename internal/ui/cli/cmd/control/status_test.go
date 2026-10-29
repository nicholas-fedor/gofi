// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/control/mocks"
)

// TestShowStatus covers status and status as JSON writing the state, and a failed status call
// naming what failed.
func TestShowStatus(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Twice()
	player.EXPECT().Status(mock.Anything).Return(remote.Status{}, errWrite).Twice()

	var out bytes.Buffer

	require.NoError(t, showStatus(ctx, player, &out))
	require.NoError(t, showStatusJSON(ctx, player, &out))
	assert.Contains(t, out.String(), "paused  untitled")
	assert.Contains(t, out.String(), `"current":10`)

	require.EqualError(t, showStatus(ctx, player, &out), "status: write refused")
	require.EqualError(t, showStatusJSON(ctx, player, &out), "status: write refused")
}

// TestWriteStatus covers these cases:
//   - the two status lines.
//   - an hour-long track.
//   - a playback error.
//   - an empty queue.
//   - an entry that is opening.
func TestWriteStatus(t *testing.T) {
	t.Parallel()

	st := designStatus()

	var out bytes.Buffer
	require.NoError(t, writeStatus(&out, &st))
	assert.Equal(t, "paused  untitled\n1:01 / 1:02:05 · volume 70% · repeat all · shuffle on\n", out.String())

	st = remote.Status{Status: "stopped", Repeat: "off", Error: "decode failed", Volume: 1}
	out.Reset()
	require.NoError(t, writeStatus(&out, &st))
	assert.Equal(t, "stopped  nothing queued\n0:00 / 0:00 · volume 100% · repeat off · shuffle off\n"+
		"error  decode failed\n", out.String())

	require.ErrorIs(t, writeStatus(failWriter{}, &st), errWrite)

	radio := designStatus()
	radio.StreamTitle = "Air - La femme d'argent"

	out.Reset()
	require.NoError(t, writeStatus(&out, &radio))
	assert.True(t, strings.HasPrefix(out.String(), "paused  Air - La femme d'argent · untitled\n"))

	loading := designStatus()
	loading.Status, loading.Loading = "playing", true

	out.Reset()
	require.NoError(t, writeStatus(&out, &loading))
	assert.True(t, strings.HasPrefix(out.String(), "loading  untitled\n"), "an entry that opens reads loading")
}

// TestWriteStatusJSON covers the state written as one JSON line.
func TestWriteStatusJSON(t *testing.T) {
	t.Parallel()

	st := remote.Status{Status: "stopped", Repeat: "off"}

	var out bytes.Buffer
	require.NoError(t, writeStatusJSON(&out, &st))
	assert.JSONEq(t, `{"status":"stopped","repeat":"off","version":0,"queueVersion":0,"current":0,
		"positionMs":0,"durationMs":0,"queueLength":0,"volume":0,"shuffle":false}`, out.String())

	require.ErrorIs(t, writeStatusJSON(failWriter{}, &st), errWrite)
}
