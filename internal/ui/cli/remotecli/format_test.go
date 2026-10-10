// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// errWrite is the error failWriter returns.
var errWrite = errors.New("write refused")

// failWriter refuses every write, to cover write failures.
type failWriter struct{}

// Write refuses the write.
//
// Returns:
//   - int: zero.
//   - error: errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// designStatus returns a paused queue of two entries, the second one current.
//
// Returns:
//   - ipc.Status: the state.
func designStatus() ipc.Status {
	return ipc.Status{
		Status: "paused", Repeat: "all", Error: "",
		Queue: []ipc.Entry{
			{
				Source: "local", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine",
				ID: 9, DurationMs: 379000, Year: 1998,
			},
			{Source: "local", Title: "untitled", Artist: "", Album: "", ID: 10, DurationMs: 3725000, Year: 0},
		},
		Version: 4, Current: 10, PositionMs: 61000, DurationMs: 3725000, Volume: 0.7, Shuffle: true,
	}
}

// TestWriteStatus covers the two status lines, an hour-long track, a playback error, an empty
// queue, and an entry that is opening.
func TestWriteStatus(t *testing.T) {
	t.Parallel()

	st := designStatus()

	var out bytes.Buffer
	require.NoError(t, WriteStatus(&out, &st))
	assert.Equal(t, "paused  untitled\n1:01 / 1:02:05 · volume 70% · repeat all · shuffle on\n", out.String())

	st = ipc.Status{Status: "stopped", Repeat: "off", Error: "decode failed", Volume: 1}
	out.Reset()
	require.NoError(t, WriteStatus(&out, &st))
	assert.Equal(t, "stopped  nothing queued\n0:00 / 0:00 · volume 100% · repeat off · shuffle off\n"+
		"error  decode failed\n", out.String())

	require.ErrorIs(t, WriteStatus(failWriter{}, &st), errWrite)

	radio := designStatus()
	radio.StreamTitle = "Air - La femme d'argent"

	out.Reset()
	require.NoError(t, WriteStatus(&out, &radio))
	assert.True(t, strings.HasPrefix(out.String(), "paused  Air - La femme d'argent · untitled\n"))

	loading := designStatus()
	loading.Status, loading.Loading = "playing", true

	out.Reset()
	require.NoError(t, WriteStatus(&out, &loading))
	assert.True(t, strings.HasPrefix(out.String(), "loading  untitled\n"), "an entry that opens reads loading")
}

// TestWriteStatusJSON covers the state written as one JSON line.
func TestWriteStatusJSON(t *testing.T) {
	t.Parallel()

	st := ipc.Status{Status: "stopped", Repeat: "off", Queue: []ipc.Entry{}}

	var out bytes.Buffer
	require.NoError(t, WriteStatusJSON(&out, &st))
	assert.JSONEq(t, `{"status":"stopped","repeat":"off","queue":[],"version":0,"current":0,
		"positionMs":0,"durationMs":0,"volume":0,"shuffle":false}`, out.String())

	require.ErrorIs(t, WriteStatusJSON(failWriter{}, &st), errWrite)
}

// TestWriteQueue covers the current entry's marker, aligned IDs, a radio station reading live in
// place of a length, and an empty queue.
func TestWriteQueue(t *testing.T) {
	t.Parallel()

	st := designStatus()

	var out bytes.Buffer
	require.NoError(t, WriteQueue(&out, &st))
	assert.Equal(t, "   9  Angel · Massive Attack · Mezzanine  6:19\n▶ 10  untitled  1:02:05\n", out.String())

	live := designStatus()
	live.Queue = append(live.Queue, ipc.Entry{Source: radio.Name, Title: "Groove Salad", ID: 11})
	out.Reset()
	require.NoError(t, WriteQueue(&out, &live))
	assert.Contains(t, out.String(), "  11  Groove Salad  live\n")

	empty := ipc.Status{}
	out.Reset()
	require.NoError(t, WriteQueue(&out, &empty))
	assert.Equal(t, "the queue is empty\n", out.String())

	require.ErrorIs(t, WriteQueue(failWriter{}, &st), errWrite)
	require.ErrorIs(t, WriteQueue(failWriter{}, &empty), errWrite)
}
