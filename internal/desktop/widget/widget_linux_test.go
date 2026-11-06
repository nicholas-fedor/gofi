// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus/bustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// waitTimeout bounds every wait for the object.
const waitTimeout = 5 * time.Second

// errBoom is the failure of a fake.
var errBoom = errors.New("boom")

// fakeCtrl plays the playback controller: it streams the snapshots the test sends and records
// the commands.
type fakeCtrl struct {
	// err fails every command when set.
	err error
	// states are the snapshots.
	states chan playback.State
	// calls are the commands, such as Next or SetVolume 0.55.
	calls []string
	// mu guards calls.
	mu sync.Mutex
}

// fakeApp plays gofi serve: it records Raise and Quit.
type fakeApp struct {
	// calls are Raise and Quit, in order.
	calls []string
	// mu guards calls.
	mu sync.Mutex
}

// rig is the widget's object on a private bus, with the fakes it talks to.
type rig struct {
	// ctrl is the controller.
	ctrl *fakeCtrl
	// app is gofi serve, or nil.
	app *fakeApp
	// client is a connection of the test's own.
	client *dbus.Conn
	// signals receives what the object signals.
	signals chan *dbus.Signal
	// done receives what the object's serve returns.
	done chan error
}

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Toggle records the call.
func (c *fakeCtrl) Toggle(context.Context) error { return c.record("Toggle") }

// Next records the call.
func (c *fakeCtrl) Next(context.Context) error { return c.record("Next") }

// Prev records the call.
func (c *fakeCtrl) Prev(context.Context) error { return c.record("Prev") }

// Seek records the call.
func (c *fakeCtrl) Seek(_ context.Context, pos time.Duration) error {
	return c.record("Seek " + pos.String())
}

// SetVolume records the call.
func (c *fakeCtrl) SetVolume(_ context.Context, volume float64) error {
	return c.record(fmt.Sprintf("SetVolume %.2f", volume))
}

// SetShuffle records the call.
func (c *fakeCtrl) SetShuffle(_ context.Context, on bool) error {
	return c.record(fmt.Sprintf("SetShuffle %t", on))
}

// SetRepeat records the call.
func (c *fakeCtrl) SetRepeat(_ context.Context, mode playback.Repeat) error {
	return c.record("SetRepeat " + mode.String())
}

// record keeps a call.
func (c *fakeCtrl) record(call string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.calls = append(c.calls, call)

	return c.err
}

// made returns the calls.
func (c *fakeCtrl) made() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.calls)
}

// Raise records the call.
func (a *fakeApp) Raise(context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.calls = append(a.calls, "Raise")

	return nil
}

// Quit records the call.
func (a *fakeApp) Quit() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.calls = append(a.calls, "Quit")
}

// made returns the calls.
func (a *fakeApp) made() []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.Clone(a.calls)
}

// startRig serves the object on a private bus with first as its first snapshot. When serving is
// true, it serves as gofi serve. startRig waits until the object owns its name.
func startRig(t *testing.T, first *playback.State, serving bool) *rig {
	t.Helper()

	address := bustest.Start(t)
	r := &rig{
		ctrl: &fakeCtrl{err: nil, states: make(chan playback.State, 1), calls: nil, mu: sync.Mutex{}}, app: nil,
		client: bustest.Dial(t, address), signals: make(chan *dbus.Signal, 16), done: make(chan error, 1),
	}

	var app App

	if serving {
		r.app = &fakeApp{calls: nil, mu: sync.Mutex{}}
		app = r.app
	}

	require.NoError(t, r.client.AddMatchSignal(dbus.WithMatchObjectPath(objectPath)))
	r.client.Signal(r.signals)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	w := &widget{
		ctx: ctx, ctrl: r.ctrl, app: app, art: nil, now: time.Now, log: &log, props: nil,
		sent: publisher{last: snapshot{}, still: "", published: false},
	}

	r.ctrl.states <- *first

	go func() { r.done <- w.serve(bustest.Dial(t, address), r.ctrl.states) }()

	t.Cleanup(func() {
		cancel()
		close(r.ctrl.states)

		// The test's context ends before its cleanups and stops the bus daemon with it, so the
		// object ends either with its subscription or with its connection.
		err := <-r.done
		if err != nil {
			assert.ErrorIs(t, err, bus.ErrLost)
		}
	})

	require.Eventually(t, func() bool {
		var owned bool

		err := r.client.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, BusName).Store(&owned)

		return err == nil && owned
	}, waitTimeout, 10*time.Millisecond)

	return r
}

// object returns the widget's object as the client sees it.
func (r *rig) object() dbus.BusObject {
	return r.client.Object(BusName, objectPath)
}

// snapshot reads the Snapshot property.
func (r *rig) snapshot(t *testing.T) snapshot {
	t.Helper()

	value, err := r.object().GetProperty(BusName + "." + propSnapshot)
	require.NoError(t, err)

	return decode(t, value)
}

// decode reads a snapshot from the value of the Snapshot property.
func decode(t *testing.T, value dbus.Variant) snapshot {
	t.Helper()

	text, ok := value.Value().(string)
	require.True(t, ok, "%v", value)

	var snap snapshot

	require.NoError(t, json.Unmarshal([]byte(text), &snap))

	return snap
}

// changed waits for the next PropertiesChanged and returns the snapshot it carries.
func (r *rig) changed(t *testing.T) snapshot {
	t.Helper()

	timeout := time.After(waitTimeout)

	for {
		select {
		case sig := <-r.signals:
			if sig.Name != "org.freedesktop.DBus.Properties.PropertiesChanged" {
				continue
			}

			props, ok := sig.Body[1].(map[string]dbus.Variant)
			require.True(t, ok)

			return decode(t, props[propSnapshot])
		case <-timeout:
			require.FailNow(t, "no PropertiesChanged")
		}
	}
}

// playingAt returns a snapshot of the first test queue playing its second entry at a position.
func playingAt(pos time.Duration) playback.State {
	return playback.State{
		Queue:  []playback.Entry{queued(1, "Angel"), queued(2, "Dissolved Girl"), queued(3, "Man Next Door")},
		Status: playback.StatusPlaying, Current: 2, Position: pos, Volume: 1,
	}
}

// TestWidgetServes covers the object as the widget finds it: its name, the first snapshot, and
// the nodes above it that lead busctl tree to it.
func TestWidgetServes(t *testing.T) {
	t.Parallel()

	first := playingAt(2 * time.Second)
	r := startRig(t, &first, true)

	snap := r.snapshot(t)
	require.NotNil(t, snap.Track)
	assert.Equal(t, "Dissolved Girl", snap.Track.Title)
	assert.True(t, snap.CanOpen)

	var xml string

	require.NoError(t, r.client.Object(BusName, "/com").
		Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml))
	assert.Contains(t, xml, `<node name="nickfedor">`)

	require.NoError(t, r.object().Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml))
	assert.Contains(t, xml, `<method name="SetRepeat">`)
	assert.Contains(t, xml, `<property name="Snapshot" type="s" access="read">`)
}

// TestWidgetPublishes covers the snapshots the widget hears of: not a position that moves as it
// plays, then a change of entry.
func TestWidgetPublishes(t *testing.T) {
	t.Parallel()

	first := playingAt(2 * time.Second)
	r := startRig(t, &first, true)

	tick := playingAt(2*time.Second + 100*time.Millisecond)
	r.ctrl.states <- tick

	next := playingAt(0)
	next.Current = 3
	r.ctrl.states <- next

	snap := r.changed(t)
	require.NotNil(t, snap.Track)
	assert.Equal(t, "Man Next Door", snap.Track.Title, "the tick did not go out")
}

// TestNameTaken covers another process that owns the name, which ends the object.
func TestNameTaken(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	owner := bustest.Dial(t, address)

	reply, err := owner.RequestName(BusName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	require.Equal(t, dbus.RequestNameReplyPrimaryOwner, reply)

	states := make(chan playback.State, 1)
	states <- playingAt(0)

	log := zerolog.Nop()
	w := &widget{
		ctx: t.Context(), ctrl: &fakeCtrl{err: nil, states: states, calls: nil, mu: sync.Mutex{}}, app: nil, art: nil,
		now: time.Now, log: &log, props: nil, sent: publisher{last: snapshot{}, still: "", published: false},
	}

	require.ErrorIs(t, w.serve(bustest.Dial(t, address), states), bus.ErrNameTaken)
}

// newWidget returns an object for ctrl that logs to buf, not on any bus yet.
func newWidget(t *testing.T, ctrl Controller, buf *bytes.Buffer) *widget {
	t.Helper()

	log := zerolog.New(buf)

	return &widget{
		ctx: t.Context(), ctrl: ctrl, app: nil, art: nil, now: time.Now, log: &log, props: nil,
		sent: publisher{last: snapshot{}, still: "", published: false},
	}
}

// TestServeLostBus covers a connection that closes under the object, as when the bus daemon
// stops. serve returns an error, so that its supervisor connects again.
func TestServeLostBus(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	conn := bustest.Dial(t, address)
	client := bustest.Dial(t, address)
	ctrl := &fakeCtrl{err: nil, states: make(chan playback.State, 1), calls: nil, mu: sync.Mutex{}}
	done := make(chan error, 1)

	var buf bytes.Buffer

	ctrl.states <- playingAt(0)

	go func() { done <- newWidget(t, ctrl, &buf).serve(conn, ctrl.states) }()

	require.Eventually(t, func() bool {
		var owned bool

		err := client.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, BusName).Store(&owned)

		return err == nil && owned
	}, waitTimeout, 5*time.Millisecond, "the object claims its name")

	// The subscription holds one snapshot, so the second send returns only once the object's loop
	// took the first, past its claim of the name.
	ctrl.states <- playingAt(time.Second)
	ctrl.states <- playingAt(2 * time.Second)

	require.NoError(t, conn.Close())

	select {
	case err := <-done:
		require.ErrorIs(t, err, bus.ErrLost)
	case <-time.After(waitTimeout):
		require.FailNow(t, "the object went on without its bus")
	}
}

// TestServeEnds covers a subscription that closes before its first snapshot, which ends the
// object with nothing to serve.
func TestServeEnds(t *testing.T) {
	t.Parallel()

	conn := bustest.Dial(t, bustest.Start(t))

	var buf bytes.Buffer

	closed := &fakeCtrl{err: nil, states: make(chan playback.State), calls: nil, mu: sync.Mutex{}}
	close(closed.states)
	require.NoError(t, newWidget(t, closed, &buf).serve(conn, closed.states))
}

// TestServeLeavesConnection covers the end of an object on a connection it shares: the
// connection stays open, the name is free and the object and the nodes above it are gone.
func TestServeLeavesConnection(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	conn, client := bustest.Dial(t, address), bustest.Dial(t, address)

	var buf bytes.Buffer

	ctrl := &fakeCtrl{err: nil, states: make(chan playback.State, 1), calls: nil, mu: sync.Mutex{}}
	ctrl.states <- playingAt(0)
	close(ctrl.states)

	require.NoError(t, newWidget(t, ctrl, &buf).serve(conn, ctrl.states))
	assert.True(t, conn.Connected(), "the shared connection stays open")

	var owner string

	err := client.BusObject().CallWithContext(t.Context(), "org.freedesktop.DBus.GetNameOwner", 0, BusName).
		Store(&owner)
	require.Error(t, err, "the name is free")

	var value dbus.Variant

	err = client.Object(conn.Names()[0], objectPath).
		CallWithContext(t.Context(), ifaceProperties+".Get", 0, BusName, propSnapshot).Store(&value)
	require.Error(t, err, "the object is off the connection")

	// godbus describes any path, so the parent's description shows whether the object is gone.
	var described string

	err = client.Object(conn.Names()[0], "/com/nickfedor").
		CallWithContext(t.Context(), introspectable+".Introspect", 0).Store(&described)
	require.NoError(t, err)
	assert.NotContains(t, described, "Gofi1", "the nodes above it are gone")
}

// TestPublishMissed covers snapshots that do not go out: one whose volume JSON cannot hold, and
// one on a connection that closed. Each is logged, and the next snapshot is offered either way.
func TestPublishMissed(t *testing.T) {
	t.Parallel()

	conn := bustest.Dial(t, bustest.Start(t))

	var buf bytes.Buffer

	w := newWidget(t, &fakeCtrl{err: nil, states: nil, calls: nil, mu: sync.Mutex{}}, &buf)
	first := playingAt(0)
	snap := snapshotOf(&first, nil, time.Now(), false)

	_, err := w.sent.due(&snap)
	require.NoError(t, err)
	require.NoError(t, w.export(conn, &snap))

	broken := playingAt(0)
	broken.Volume = math.NaN()
	w.publish(&broken)
	assert.False(t, w.sent.published)

	require.NoError(t, conn.Close())

	next := playingAt(0)
	next.Current = 3
	w.publish(&next)
	assert.False(t, w.sent.published)
	assert.Equal(t, 2, strings.Count(buf.String(), "could not update the widget's snapshot"))
}
