// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/mpris/mocks"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestFollowSignals covers what clients hear as snapshots arrive. PropertiesChanged carries the
// properties that changed and never the position. Seeked comes when the controller counts a
// seek. A
// snapshot that only moves the position signals nothing, so the next signal belongs to the
// snapshot after it.
func TestFollowSignals(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPaused, 10*time.Second))

	playing := song(playback.StatusPlaying, 10*time.Second)
	playing.Volume, playing.Shuffle, playing.Repeat = 0.75, true, queue.RepeatOne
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
	paused.Volume, paused.Shuffle, paused.Repeat = 0.75, true, queue.RepeatOne
	f.push(paused)
	f.signal(t)

	f.push(&playback.State{
		Err: nil, StreamTitle: "", Queue: paused.Queue, Stream: audio.Live{}, Version: 4, Current: 7,
		Position: 10 * time.Second, Duration: paused.Duration, Volume: 0.75, Status: playback.StatusPaused,
		Repeat: queue.RepeatOne, Shuffle: true,
	})

	jumped := *paused
	jumped.Position, jumped.Seeks = 4*time.Minute, paused.Seeks+1
	f.push(&jumped)

	sig = f.signal(t)
	assert.Equal(t, ifacePlayer+".Seeked", sig.Name)
	assert.Equal(t, []any{int64(240_000_000)}, sig.Body)
}

// TestFollowStoredCover covers a cover the art cache stores after the entry started, while the
// entry is paused, so no snapshot comes: clients hear of the cover at once.
func TestFollowStoredCover(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	paused := withAlbum(coverAlbum)
	paused.Status = playback.StatusPaused

	f, ctx := newFixture(t, address, paused)

	var kept atomic.Bool

	covers := fakeCovers{
		find:   func(_, album string) (string, bool) { return coverPath, kept.Load() && album == coverAlbum },
		stored: make(chan struct{}, 1),
	}
	conn := bustest.Dial(t, address)

	go func() {
		f.result = New(nil, f.ctrl, covers, nil, nil, nopLog()).serve(ctx, conn, f.states)
		close(f.done)
	}()

	t.Cleanup(func() { _ = f.stop(t) })

	f.waitOwner(t, busName)

	// A change the player signals shows it follows the snapshots, so it already told the
	// metadata without the cover.
	louder := *paused
	louder.Volume = 0.9
	f.push(&louder)
	f.signal(t)

	kept.Store(true)
	covers.stored <- struct{}{}

	sig := f.signal(t)
	require.Equal(t, ifaceProps+".PropertiesChanged", sig.Name)
	require.Len(t, sig.Body, 3)

	changed, ok := sig.Body[1].(map[string]dbus.Variant)
	require.True(t, ok)

	meta, ok := changed[propMetadata].Value().(map[string]dbus.Variant)
	require.True(t, ok, "the metadata changed")
	assert.Equal(t, "file:///cache/gofi/art/cover%20one.png", meta[propArtURL].Value())
}

// TestServeReleasesName covers the end of a player. Once its context ends, serve returns and
// the bus name is free again.
func TestServeReleasesName(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPlaying, 0))

	require.NoError(t, f.stop(t))
	assert.False(t, hasOwner(t, f.client, busName))
}

// TestServeInstanceName covers a second gofi on one bus, whose player takes the instance name
// the spec allows and runs on without gofi's own name, which the first keeps. It also covers a
// third, for which no name is left.
func TestServeInstanceName(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))

	other := bustest.Dial(t, address)
	_, err := other.RequestName(busName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	_, err = other.RequestName(ExtensionName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	done := make(chan error, 1)

	go func() {
		done <- New(nil, f.ctrl, nil, nil, nil, nopLog()).serve(ctx, bustest.Dial(t, address), f.states)
	}()

	instance := busName + ".instance" + strconv.Itoa(os.Getpid())
	f.waitOwner(t, instance)

	var ext map[string]dbus.Variant

	require.NoError(t, f.client.Object(instance, objectPath).
		CallWithContext(t.Context(), ifaceProps+".GetAll", 0, ExtensionName).Store(&ext))
	assert.Equal(t, uint32(1), ext[propVersion].Value(), "the extension serves without gofi's name")

	_, err = bus.Own(t.Context(), other, busName, instance)
	require.ErrorIs(t, err, bus.ErrNameTaken, "both names are owned")

	f.cancel()
	require.NoError(t, <-done)
}

// TestServeLostBus covers a connection that closes under the player, as when the bus daemon
// stops. serve returns an error, so that its supervisor connects again.
func TestServeLostBus(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))
	conn := bustest.Dial(t, address)
	controls := New(nil, f.ctrl, nil, nil, nil, nopLog())
	done := make(chan error, 1)

	go func() { done <- controls.serve(ctx, conn, f.states) }()

	// A change the player signals shows it follows the snapshots, past claiming its name.
	f.push(song(playback.StatusPaused, 0))
	f.signal(t)
	require.NoError(t, conn.Close())

	select {
	case err := <-done:
		require.ErrorIs(t, err, bus.ErrLost)
	case <-time.After(waitTimeout):
		require.FailNow(t, "the player went on without its bus")
	}
}

// TestServeFailures covers a player that cannot start or has nothing to follow: a subscription
// that closed at once, and a closed connection.
func TestServeFailures(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)

	t.Run("controller stopped", func(t *testing.T) {
		t.Parallel()

		states := make(chan playback.State)
		close(states)

		controls := New(nil, mocks.NewMockPlayer(t), nil, nil, nil, nopLog())
		require.NoError(t, controls.serve(t.Context(), bustest.Dial(t, address), states))
	})

	t.Run("closed connection", func(t *testing.T) {
		t.Parallel()

		f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))

		conn := bustest.Dial(t, address)
		require.NoError(t, conn.Close())

		require.Error(t, New(nil, f.ctrl, nil, nil, nil, nopLog()).serve(ctx, conn, f.states))
	})
}

// TestRun covers the whole player on the shared session connection, which serves until its
// context ends. The connection stays open after it, with the name released and the player taken
// off it, so a later run serves on the same connection.
func TestRun(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	session := bus.NewSession(func(ctx context.Context) (*dbus.Conn, error) { return bus.Dial(ctx, address) })
	t.Cleanup(func() { _ = session.Close() })

	for run := range 2 {
		f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))
		controls := New(session, f.ctrl, nil, nil, nil, nopLog())

		done := make(chan error, 1)

		go func() { done <- controls.Run(ctx, f.states) }()

		f.waitOwner(t, busName)
		f.waitOwner(t, ExtensionName)
		assert.Equal(t, "gofi", f.get(t, ifaceRoot, "Identity"), "run %d", run)

		f.cancel()

		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(waitTimeout):
			require.FailNow(t, "Run did not return")
		}

		conn, err := session.Conn(t.Context())
		require.NoError(t, err)
		assert.True(t, conn.Connected(), "the shared connection stays open")
		assert.False(t, hasOwner(t, f.client, busName), "the name is released")
		assert.False(t, hasOwner(t, f.client, ExtensionName), "gofi's name is released")

		var identity dbus.Variant

		err = conn.Object(conn.Names()[0], objectPath).
			CallWithContext(t.Context(), ifaceProps+".Get", 0, ifaceRoot, "Identity").Store(&identity)
		require.Error(t, err, "the player is off the connection")
	}
}

// TestRunNoBus covers a session without a bus, which Run reports as unreachable so that gofi
// runs on without media controls.
func TestRunNoBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	session := bus.NewSession(bus.Connect)
	t.Cleanup(func() { _ = session.Close() })

	err := New(session, mocks.NewMockPlayer(t), nil, nil, nil, nopLog()).Run(t.Context(), make(chan playback.State))
	require.ErrorIs(t, err, bus.ErrUnreachable)
	require.ErrorIs(t, err, followers.ErrUnavailable)
}
