// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// fixture is a player served on a private bus for a mock controller, with a client to call it.
type fixture struct {
	// ctrl is the controller the player drives.
	ctrl *playbackmocks.MockTransport
	// states is the subscription, which the test fills and the fixture closes when the player's
	// context ends.
	states chan playback.State
	// client is a connection of the test's own on the bus.
	client *dbus.Conn
	// player is the player object as the client sees it.
	player dbus.BusObject
	// signals receives what the player signals.
	signals chan *dbus.Signal
	// cancel ends the player's context.
	cancel context.CancelFunc
	// done is closed when serve returns.
	done chan struct{}
	// result is what serve returned, once done is closed.
	result error
	// app raises and quits gofi serve, or is nil.
	app App
}

// waitTimeout bounds every wait for the player.
const waitTimeout = 5 * time.Second

// startPlayer serves a player whose first snapshot is first, on a private bus.
//
// Parameters:
//   - t: the test the player belongs to.
//   - first: the snapshot the subscription starts with.
//
// Returns:
//   - *fixture: the running player, stopped when the test ends.
func startPlayer(t *testing.T, first *playback.State) *fixture {
	t.Helper()

	return startApp(t, first, nil)
}

// startApp serves a player of gofi serve on a private bus. app raises and quits it, and its
// first snapshot is first.
//
// Parameters:
//   - t: the test the player belongs to.
//   - first: the snapshot the subscription starts with.
//   - app: raises and quits gofi serve, or nil for a gofi that runs its own TUI.
//
// Returns:
//   - *fixture: the running player, stopped when the test ends.
func startApp(t *testing.T, first *playback.State, app App) *fixture {
	t.Helper()

	address := bustest.Start(t)
	f, ctx := newFixture(t, address, first)
	f.app = app
	conn := bustest.Dial(t, address)

	go func() {
		f.result = New(nil, f.ctrl, nil, nil, nil, f.app, nopLog()).serve(ctx, conn, f.states)
		close(f.done)
	}()

	// Wait for serve, so that nothing calls the mock after the test.
	t.Cleanup(func() { _ = f.stop(t) })

	f.waitOwner(t, busName)

	return f
}

// newFixture returns a fixture whose player the test has still to serve. The subscription of its
// mock controller starts with first. Its client, on the bus at address, hears the player's signals.
//
// Parameters:
//   - t: the test the fixture belongs to.
//   - address: the bus address.
//   - first: the snapshot the subscription starts with.
//
// Returns:
//   - *fixture: the fixture.
//   - context.Context: the player's context, which stopping the fixture ends.
func newFixture(t *testing.T, address string, first *playback.State) (*fixture, context.Context) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	client := bustest.Dial(t, address)

	f := &fixture{
		ctrl:    playbackmocks.NewMockTransport(t),
		states:  make(chan playback.State, 1),
		client:  client,
		player:  client.Object(busName, objectPath),
		signals: make(chan *dbus.Signal, 16),
		cancel:  cancel,
		done:    make(chan struct{}),
		result:  nil,
	}

	f.states <- *first

	// Like the supervisor, end the subscription once the player's context ends.
	context.AfterFunc(ctx, func() { close(f.states) })

	require.NoError(t, client.AddMatchSignal(dbus.WithMatchObjectPath(objectPath)))
	client.Signal(f.signals)

	t.Cleanup(cancel)

	return f, ctx
}

// push hands the player a snapshot.
//
// Parameters:
//   - st: the snapshot.
func (f *fixture) push(st *playback.State) {
	f.states <- *st
}

// call calls a method of the player.
//
// Parameters:
//   - t: the test.
//   - method: the interface and member, such as org.mpris.MediaPlayer2.Player.Next.
//   - args: the method's arguments.
//
// Returns:
//   - *dbus.Call: the finished call.
func (f *fixture) call(t *testing.T, method string, args ...any) *dbus.Call {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), waitTimeout)
	defer cancel()

	return f.player.CallWithContext(ctx, method, 0, args...)
}

// get reads a property of the player.
//
// Parameters:
//   - t: the test.
//   - iface: the interface of the property.
//   - name: the property name.
//
// Returns:
//   - any: the property value.
func (f *fixture) get(t *testing.T, iface, name string) any {
	t.Helper()

	var value dbus.Variant
	require.NoError(t, f.call(t, ifaceProps+".Get", iface, name).Store(&value))

	return value.Value()
}

// signal waits for the next signal from the player's MPRIS interfaces, passing over those of gofi's
// extension.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *dbus.Signal: the signal.
func (f *fixture) signal(t *testing.T) *dbus.Signal {
	t.Helper()

	for {
		sig := f.anySignal(t)
		if len(sig.Body) == 0 || sig.Body[0] != extensionName {
			return sig
		}
	}
}

// extensionSignal waits for the next PropertiesChanged of gofi's extension, passing over the
// player's other signals.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - map[string]dbus.Variant: the properties that changed.
func (f *fixture) extensionSignal(t *testing.T) map[string]dbus.Variant {
	t.Helper()

	for {
		sig := f.anySignal(t)
		if len(sig.Body) == 3 && sig.Body[0] == extensionName {
			changed, ok := sig.Body[1].(map[string]dbus.Variant)
			require.True(t, ok)

			return changed
		}
	}
}

// anySignal waits for the next signal from the player.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *dbus.Signal: the signal.
func (f *fixture) anySignal(t *testing.T) *dbus.Signal {
	t.Helper()

	select {
	case sig := <-f.signals:
		return sig
	case <-time.After(waitTimeout):
		require.FailNow(t, "no signal from the player")

		return nil
	}
}

// stop ends the player's context and waits for serve to return, and returns the same when called
// again.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - error: what serve returned.
func (f *fixture) stop(t *testing.T) error {
	t.Helper()

	f.cancel()

	select {
	case <-f.done:
		return f.result
	case <-time.After(waitTimeout):
		require.FailNow(t, "the player did not stop")

		return nil
	}
}

// waitOwner waits until someone owns name on the client's bus.
//
// Parameters:
//   - t: the test.
//   - name: the bus name.
func (f *fixture) waitOwner(t *testing.T, name string) {
	t.Helper()

	require.Eventually(t, func() bool { return hasOwner(t, f.client, name) }, waitTimeout, 5*time.Millisecond)
}

// hasOwner reports whether someone owns name on the bus of conn.
//
// Parameters:
//   - t: the test.
//   - conn: a connection to the bus.
//   - name: the bus name.
//
// Returns:
//   - bool: whether the name has an owner.
func hasOwner(t *testing.T, conn *dbus.Conn, name string) bool {
	t.Helper()

	var owned bool
	require.NoError(t, conn.BusObject().CallWithContext(t.Context(),
		"org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned))

	return owned
}

// nopLog returns a logger that drops everything.
//
// Returns:
//   - *zerolog.Logger: the logger.
func nopLog() *zerolog.Logger {
	log := zerolog.Nop()

	return &log
}

// song returns a snapshot of one local song, current in state status and with a known length.
//
// Parameters:
//   - status: the transport status.
//   - pos: the position.
//
// Returns:
//   - *playback.State: the snapshot.
func song(status playback.Status, pos time.Duration) *playback.State {
	return &playback.State{
		Err:         nil,
		StreamTitle: "",
		Queue: []queue.Entry{{ID: 7, Item: queue.Item{
			Source: "local", Ref: "/music/So What.flac", Title: "So What", Artist: "Miles Davis",
			Album: "Kind of Blue", Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0},
			Year: 1959, Duration: 0,
		}}},
		Stream:   audio.Live{},
		Version:  1,
		Current:  7,
		Position: pos,
		Duration: 9 * time.Minute,
		Volume:   0.5,
		Status:   status,
		Repeat:   queue.RepeatOff,
		Shuffle:  false,
	}
}
