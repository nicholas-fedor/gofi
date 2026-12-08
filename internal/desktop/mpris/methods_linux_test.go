// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/mpris/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// errBroken is a controller failure whose text no client may see.
var errBroken = errors.New("open /home/someone/secret.flac: broken")

// TestTransportMethods covers each transport method, which runs one controller command.
func TestTransportMethods(t *testing.T) {
	t.Parallel()

	// tests lists each method with the command it expects.
	tests := []struct {
		expect func(*playbackmocks.MockTransport_Expecter)
		method string
	}{
		{method: "Next", expect: func(e *playbackmocks.MockTransport_Expecter) { e.Next(mock.Anything).Return(nil) }},
		{method: "Previous", expect: func(e *playbackmocks.MockTransport_Expecter) { e.Prev(mock.Anything).Return(nil) }},
		{method: "Pause", expect: func(e *playbackmocks.MockTransport_Expecter) { e.Pause(mock.Anything).Return(nil) }},
		{method: "PlayPause", expect: func(e *playbackmocks.MockTransport_Expecter) { e.Toggle(mock.Anything).Return(nil) }},
		{method: "Stop", expect: func(e *playbackmocks.MockTransport_Expecter) { e.Stop(mock.Anything).Return(nil) }},
		{method: "Play", expect: func(e *playbackmocks.MockTransport_Expecter) { e.Resume(mock.Anything).Return(nil) }},
	}

	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			t.Parallel()

			f := startPlayer(t, song(playback.StatusPlaying, 0))
			tt.expect(f.ctrl.EXPECT())

			require.NoError(t, f.call(t, ifacePlayer+"."+tt.method).Err)
		})
	}
}

// TestCommandFailures covers what clients hear of a failed command. They hear nothing when there
// was nothing to act on. Otherwise they hear a generic failure, never the controller's own
// message.
func TestCommandFailures(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPlaying, 0))
	f.ctrl.EXPECT().Next(mock.Anything).Return(queue.ErrNothingPlaying).Once()
	f.ctrl.EXPECT().Next(mock.Anything).Return(errBroken).Once()

	require.NoError(t, f.call(t, ifacePlayer+".Next").Err)

	err := f.call(t, ifacePlayer+".Next").Err

	var dbusErr dbus.Error
	require.ErrorAs(t, err, &dbusErr)
	assert.Equal(t, "org.freedesktop.DBus.Error.Failed", dbusErr.Name)
	assert.NotContains(t, dbusErr.Error(), "secret")
}

// TestRootMethods covers Raise and Quit for a gofi that runs its own TUI. They do nothing,
// because that gofi can do neither. It also covers OpenUri, which gofi does not offer.
func TestRootMethods(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPlaying, 0))

	require.NoError(t, f.call(t, ifaceRoot+".Raise").Err)
	require.NoError(t, f.call(t, ifaceRoot+".Quit").Err)

	var dbusErr dbus.Error
	require.ErrorAs(t, f.call(t, ifacePlayer+".OpenUri", "file:///music/a.flac").Err, &dbusErr)
	assert.Equal(t, errNotSupported, dbusErr.Name)
}

// TestRootMethodsApp covers the root methods of the player that gofi serve runs:
//   - Raise opens the TUI and tells the client when that failed.
//   - Quit stops gofi serve.
//   - both are offered.
func TestRootMethodsApp(t *testing.T) {
	t.Parallel()

	app := mocks.NewMockApp(t)
	f := startApp(t, song(playback.StatusPlaying, 0), app)

	app.EXPECT().Raise(mock.Anything).Return(nil).Once()
	require.NoError(t, f.call(t, ifaceRoot+".Raise").Err)

	app.EXPECT().Raise(mock.Anything).Return(errBroken).Once()

	var dbusErr dbus.Error
	require.ErrorAs(t, f.call(t, ifaceRoot+".Raise").Err, &dbusErr)
	assert.Equal(t, "org.freedesktop.DBus.Error.Failed", dbusErr.Name)
	assert.NotContains(t, dbusErr.Error(), "secret", "the client hears no detail")

	app.EXPECT().Quit().Return().Once()
	require.NoError(t, f.call(t, ifaceRoot+".Quit").Err)

	assert.Equal(t, true, f.get(t, ifaceRoot, "CanRaise"))
	assert.Equal(t, true, f.get(t, ifaceRoot, "CanQuit"))
}

// TestSeek covers relative seeks:
//   - forward and back within the entry.
//   - clamped at the start.
//   - past the end as Next.
//   - nothing for an entry that cannot seek.
func TestSeek(t *testing.T) {
	t.Parallel()

	radio := song(playback.StatusPlaying, time.Minute)
	radio.Duration = 0

	// tests lists each offset with the command it expects, or none.
	tests := []struct {
		st     *playback.State
		expect func(*playbackmocks.MockTransport_Expecter)
		name   string
		offset int64
	}{
		{
			name: "forward", st: song(playback.StatusPlaying, time.Minute), offset: 5_000_000,
			expect: func(e *playbackmocks.MockTransport_Expecter) { e.Seek(mock.Anything, 65*time.Second).Return(nil) },
		},
		{
			name: "before the start", st: song(playback.StatusPaused, time.Minute), offset: -90_000_000,
			expect: func(e *playbackmocks.MockTransport_Expecter) { e.Seek(mock.Anything, time.Duration(0)).Return(nil) },
		},
		{
			name: "past the end", st: song(playback.StatusPlaying, time.Minute), offset: 600_000_000,
			expect: func(e *playbackmocks.MockTransport_Expecter) { e.Next(mock.Anything).Return(nil) },
		},
		{name: "live stream", st: radio, offset: 5_000_000, expect: nil},
		{name: "stopped", st: song(playback.StatusStopped, 0), offset: 5_000_000, expect: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := startPlayer(t, tt.st)
			if tt.expect != nil {
				tt.expect(f.ctrl.EXPECT())
			}

			require.NoError(t, f.call(t, ifacePlayer+".Seek", tt.offset).Err)
		})
	}
}

// TestSetPosition covers absolute seeks, which act only on the current track ID and within the
// entry, as the spec has it.
func TestSetPosition(t *testing.T) {
	t.Parallel()

	// tests lists each target with whether it seeks.
	tests := []struct {
		name     string
		track    dbus.ObjectPath
		position int64
		seeks    bool
	}{
		{name: "current", track: "/org/gofi/track/7", position: 30_000_000, seeks: true},
		{name: "stale track", track: "/org/gofi/track/6", position: 30_000_000},
		{name: "negative", track: "/org/gofi/track/7", position: -1},
		{name: "past the end", track: "/org/gofi/track/7", position: 600_000_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := startPlayer(t, song(playback.StatusPlaying, time.Minute))
			if tt.seeks {
				f.ctrl.EXPECT().Seek(mock.Anything, 30*time.Second).Return(nil)
			}

			require.NoError(t, f.call(t, ifacePlayer+".SetPosition", tt.track, tt.position).Err)
		})
	}
}

// TestGetProperties covers reading properties from the latest snapshot, one at a time and all
// at once. It also covers the errors for a property and an interface the object does not have.
func TestGetProperties(t *testing.T) {
	t.Parallel()

	st := song(playback.StatusPlaying, time.Minute)
	f := startPlayer(t, st)

	var all map[string]dbus.Variant
	require.NoError(t, f.call(t, ifaceProps+".GetAll", ifacePlayer).Store(&all))
	assert.Equal(t, playerProps(st), all)

	for name, want := range playerProps(st) {
		assert.Equal(t, want.Value(), f.get(t, ifacePlayer, name), name)
	}

	var root map[string]dbus.Variant
	require.NoError(t, f.call(t, ifaceProps+".GetAll", ifaceRoot).Store(&root))
	assert.Equal(t, rootProps(nil), root)
	assert.Equal(t, "gofi", f.get(t, ifaceRoot, "Identity"))
	assert.Equal(t, "gofi", f.get(t, ifaceRoot, "DesktopEntry"), "the basename of gofi.desktop")

	var dbusErr dbus.Error
	require.ErrorAs(t, f.call(t, ifaceProps+".Get", ifacePlayer, "Color").Err, &dbusErr)
	assert.Equal(t, errUnknownProperty, dbusErr.Name)

	require.ErrorAs(t, f.call(t, ifaceProps+".GetAll", "org.example.Nope").Err, &dbusErr)
	assert.Equal(t, errUnknownInterface, dbusErr.Name)

	require.ErrorAs(t, f.call(t, ifaceProps+".Get", "org.example.Nope", "Identity").Err, &dbusErr)
	assert.Equal(t, errUnknownInterface, dbusErr.Name)
}

// TestSetProperties covers writing properties. Each writable one runs its controller command.
// The rest are refused with the error the spec names.
func TestSetProperties(t *testing.T) {
	t.Parallel()

	// tests lists each write with the command it expects, or the error it gets.
	tests := []struct {
		value   any
		expect  func(*playbackmocks.MockTransport_Expecter)
		name    string
		iface   string
		prop    string
		wantErr string
	}{
		{
			name: "volume", iface: ifacePlayer, prop: "Volume", value: 0.25,
			expect: func(e *playbackmocks.MockTransport_Expecter) { e.SetVolume(mock.Anything, 0.25).Return(nil) },
		},
		{
			name: "shuffle", iface: ifacePlayer, prop: "Shuffle", value: true,
			expect: func(e *playbackmocks.MockTransport_Expecter) { e.SetShuffle(mock.Anything, true).Return(nil) },
		},
		{
			name: "loop track", iface: ifacePlayer, prop: "LoopStatus", value: "Track",
			expect: func(e *playbackmocks.MockTransport_Expecter) {
				e.SetRepeat(mock.Anything, queue.RepeatOne).Return(nil)
			},
		},
		{
			name: "loop playlist", iface: ifacePlayer, prop: "LoopStatus", value: "Playlist",
			expect: func(e *playbackmocks.MockTransport_Expecter) {
				e.SetRepeat(mock.Anything, queue.RepeatAll).Return(nil)
			},
		},
		{
			name: "loop none", iface: ifacePlayer, prop: "LoopStatus", value: "None",
			expect: func(e *playbackmocks.MockTransport_Expecter) {
				e.SetRepeat(mock.Anything, queue.RepeatOff).Return(nil)
			},
		},
		{
			name: "rate zero", iface: ifacePlayer, prop: "Rate", value: 0.0,
			expect: func(e *playbackmocks.MockTransport_Expecter) { e.Pause(mock.Anything).Return(nil) },
		},
		{name: "rate", iface: ifacePlayer, prop: "Rate", value: 2.0},
		{name: "read-only", iface: ifacePlayer, prop: "PlaybackStatus", value: "Paused", wantErr: errReadOnly},
		{name: "root", iface: ifaceRoot, prop: "Identity", value: "other", wantErr: errReadOnly},
		{name: "unknown", iface: ifacePlayer, prop: "Color", value: "red", wantErr: errUnknownProperty},
		{name: "no interface", iface: "org.example.Nope", prop: "Volume", value: 1.0, wantErr: errUnknownInterface},
		{name: "volume type", iface: ifacePlayer, prop: "Volume", value: "loud", wantErr: errInvalidArgs},
		{name: "shuffle type", iface: ifacePlayer, prop: "Shuffle", value: "yes", wantErr: errInvalidArgs},
		{name: "loop value", iface: ifacePlayer, prop: "LoopStatus", value: "Sometimes", wantErr: errInvalidArgs},
		{name: "rate type", iface: ifacePlayer, prop: "Rate", value: "fast", wantErr: errInvalidArgs},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := startPlayer(t, song(playback.StatusPlaying, 0))
			if tt.expect != nil {
				tt.expect(f.ctrl.EXPECT())
			}

			err := f.call(t, ifaceProps+".Set", tt.iface, tt.prop, dbus.MakeVariant(tt.value)).Err
			if tt.wantErr == "" {
				require.NoError(t, err)

				return
			}

			var dbusErr dbus.Error
			require.ErrorAs(t, err, &dbusErr)
			assert.Equal(t, tt.wantErr, dbusErr.Name)
		})
	}
}
