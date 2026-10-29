// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/mpris/mocks"
	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus/sessionbustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestFollowSignals covers what clients hear as snapshots arrive. PropertiesChanged carries the
// properties that changed and never the position. Seeked comes when the position jumps. A
// snapshot that only moves the position signals nothing, so the next signal belongs to the
// snapshot after it.
func TestFollowSignals(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPaused, 10*time.Second))

	playing := song(playback.StatusPlaying, 10*time.Second)
	playing.Volume, playing.Shuffle, playing.Repeat = 0.75, true, playback.RepeatOne
	f.push(playing)

	sig := f.signal(t)
	assert.Equal(t, ifaceProps+".PropertiesChanged", sig.Name)
	require.Len(t, sig.Body, 3)
	assert.Equal(t, ifacePlayer, sig.Body[0])
	assert.Equal(t, map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant("Playing"),
		"Volume":         dbus.MakeVariant(0.75),
		"Shuffle":        dbus.MakeVariant(true),
		"LoopStatus":     dbus.MakeVariant("Track"),
		"CanGoNext":      dbus.MakeVariant(true),
	}, sig.Body[1], "repeating the track gives Next an entry to play")
	assert.Equal(t, []string{}, sig.Body[2])

	assert.Equal(t, "Playing", f.get(t, ifacePlayer, "PlaybackStatus"), "reads follow the snapshots")

	paused := song(playback.StatusPaused, 10*time.Second)
	paused.Volume, paused.Shuffle, paused.Repeat = 0.75, true, playback.RepeatOne
	f.push(paused)
	f.signal(t)

	f.push(&playback.State{
		Err: nil, StreamTitle: "", Queue: paused.Queue, Stream: media.Live{}, Version: 4, Current: 7,
		Position: 10 * time.Second, Duration: paused.Duration, Volume: 0.75, Status: playback.StatusPaused,
		Repeat: playback.RepeatOne, Shuffle: true,
	})

	jumped := *paused
	jumped.Position = 4 * time.Minute
	f.push(&jumped)

	sig = f.signal(t)
	assert.Equal(t, ifacePlayer+".Seeked", sig.Name)
	assert.Equal(t, []any{int64(240_000_000)}, sig.Body)
}

// TestServeReleasesName covers the end of a player. Once its context ends, serve returns and
// the bus name is free again.
func TestServeReleasesName(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPlaying, 0))

	require.NoError(t, f.stop(t))
	assert.False(t, hasOwner(t, f.client, busName))
}

// TestServeInstanceName covers a second player on one bus, which takes the instance name the
// spec allows. It also covers a third, for which no name is left.
func TestServeInstanceName(t *testing.T) {
	t.Parallel()

	address := sessionbustest.Start(t)
	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))

	other := sessionbustest.Dial(t, address)
	_, err := other.RequestName(busName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	done := make(chan error, 1)

	go func() { done <- New(f.ctrl, nil, nil, nopLog()).serve(ctx, sessionbustest.Dial(t, address), f.states) }()

	instance := busName + ".instance" + strconv.Itoa(os.Getpid())
	f.waitOwner(t, instance)

	_, err = claim(t.Context(), other, os.Getpid())
	require.ErrorIs(t, err, ErrNameTaken, "both names are owned")

	f.cancel()
	require.NoError(t, <-done)
}

// TestServeLostBus covers a connection that closes under the player, as when the bus daemon
// stops. serve returns an error, so that its supervisor connects again.
func TestServeLostBus(t *testing.T) {
	t.Parallel()

	address := sessionbustest.Start(t)
	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))
	conn := sessionbustest.Dial(t, address)
	controls := New(f.ctrl, nil, nil, nopLog())
	done := make(chan error, 1)

	go func() { done <- controls.serve(ctx, conn, f.states) }()

	// A change the player signals shows it follows the snapshots, past claiming its name.
	f.push(song(playback.StatusPaused, 0))
	f.signal(t)
	require.NoError(t, conn.Close())

	select {
	case err := <-done:
		require.ErrorIs(t, err, sessionbus.ErrLost)
	case <-time.After(waitTimeout):
		require.FailNow(t, "the player went on without its bus")
	}
}

// TestServeFailures covers a player that cannot start or has nothing to follow: a subscription
// that closed at once, and a closed connection.
func TestServeFailures(t *testing.T) {
	t.Parallel()

	address := sessionbustest.Start(t)

	t.Run("controller stopped", func(t *testing.T) {
		t.Parallel()

		states := make(chan playback.State)
		close(states)

		controls := New(mocks.NewMockPlayer(t), nil, nil, nopLog())
		require.NoError(t, controls.serve(t.Context(), sessionbustest.Dial(t, address), states))
	})

	t.Run("closed connection", func(t *testing.T) {
		t.Parallel()

		f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))

		conn := sessionbustest.Dial(t, address)
		require.NoError(t, conn.Close())

		require.Error(t, New(f.ctrl, nil, nil, nopLog()).serve(ctx, conn, f.states))
	})
}

// TestRun covers the whole player on the bus the environment names, which serves until its
// context ends.
func TestRun(t *testing.T) {
	address := sessionbustest.Start(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)

	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))
	controls := New(f.ctrl, nil, nil, nopLog())

	done := make(chan error, 1)

	go func() { done <- controls.Run(ctx, f.states) }()

	f.waitOwner(t, busName)
	assert.Equal(t, "gofi", f.get(t, ifaceRoot, "Identity"))

	f.cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(waitTimeout):
		require.FailNow(t, "Run did not return")
	}
}

// TestRunNoBus covers a session without a bus, which Run reports as unreachable so that gofi
// runs on without media controls.
func TestRunNoBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	err := New(mocks.NewMockPlayer(t), nil, nil, nopLog()).Run(t.Context(), make(chan playback.State))
	require.ErrorIs(t, err, sessionbus.ErrUnreachable)
	require.ErrorIs(t, err, followers.ErrUnavailable)
}
