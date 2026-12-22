// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// waitTimeout bounds every wait for the tray.
const waitTimeout = 5 * time.Second

// fakeWatcher plays the desktop's tray and records the items that register.
type fakeWatcher struct {
	// items are the bus names registered, in order.
	items []string
	// mu guards items.
	mu sync.Mutex
}

// fakeCtrl plays the playback controller. Each subscription starts with the latest snapshot the
// test published and receives the ones after it, and the commands are recorded.
type fakeCtrl struct {
	// latest is the latest snapshot.
	latest playback.State
	// subs are the open subscriptions.
	subs map[chan playback.State]struct{}
	// calls are the commands, such as Next or SetVolume 0.51.
	calls []string
	// mu guards latest, subs, and calls.
	mu sync.Mutex
}

// fakeApp plays gofi serve and records Raise and Quit.
type fakeApp struct {
	// calls are Raise and Quit, in order.
	calls []string
	// mu guards calls.
	mu sync.Mutex
}

// rig is a tray on a private bus, with the fakes it talks to.
type rig struct {
	// cfg holds desktop.tray.
	cfg *settings.Settings
	// watcher is the desktop's tray.
	watcher *fakeWatcher
	// ctrl is the controller.
	ctrl *fakeCtrl
	// app is gofi serve.
	app *fakeApp
	// client is a connection of the test's own.
	client *dbus.Conn
	// watcherConn is the connection with the watcher's name.
	watcherConn *dbus.Conn
	// signals receives what the tray signals.
	signals chan *dbus.Signal
	// address is the bus's address.
	address string
}

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// RegisterStatusNotifierItem records the item.
//
// Parameters:
//   - service: the item's bus name.
//
// Returns:
//   - *dbus.Error: always nil.
func (w *fakeWatcher) RegisterStatusNotifierItem(service string) *dbus.Error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.items = append(w.items, service)

	return nil
}

// registered returns the items registered.
//
// Returns:
//   - []string: a copy of the items, in order.
func (w *fakeWatcher) registered() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.items)
}

// Subscribe returns a subscription with the latest snapshot in it, closed once the context ends.
//
// Parameters:
//   - ctx: the lifetime of the subscription.
//
// Returns:
//   - <-chan playback.State: the snapshots.
//   - error: always nil.
func (c *fakeCtrl) Subscribe(ctx context.Context) (<-chan playback.State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	states := make(chan playback.State, 1)
	states <- c.latest
	c.subs[states] = struct{}{}

	context.AfterFunc(ctx, func() {
		c.mu.Lock()
		defer c.mu.Unlock()

		delete(c.subs, states)
		close(states)
	})

	return states, nil
}

// publish hands a snapshot to every subscription, in place of one it has not taken yet.
//
// Parameters:
//   - st: the snapshot.
func (c *fakeCtrl) publish(st *playback.State) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.latest = *st

	for states := range c.subs {
		select {
		case <-states:
		default:
		}

		states <- *st
	}
}

// Toggle records the call.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) Toggle(context.Context) error { return c.record("Toggle") }

// Next records the call.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) Next(context.Context) error { return c.record("Next") }

// Prev records the call.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) Prev(context.Context) error { return c.record("Prev") }

// SetShuffle records the call.
//
// Parameters:
//   - on: whether to shuffle.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) SetShuffle(_ context.Context, on bool) error {
	return c.record(fmt.Sprintf("SetShuffle %t", on))
}

// SetRepeat records the call.
//
// Parameters:
//   - mode: the repeat mode.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) SetRepeat(_ context.Context, mode queue.Repeat) error {
	return c.record(fmt.Sprintf("SetRepeat %d", mode))
}

// SetVolume records the call.
//
// Parameters:
//   - volume: the volume.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) SetVolume(_ context.Context, volume float64) error {
	return c.record(fmt.Sprintf("SetVolume %.2f", volume))
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
//
// Returns:
//   - error: always nil.
func (c *fakeCtrl) record(call string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.calls = append(c.calls, call)

	return nil
}

// made returns the calls.
//
// Returns:
//   - []string: a copy of the calls, in order.
func (c *fakeCtrl) made() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.calls)
}

// Raise records the call.
//
// Returns:
//   - error: always nil.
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
//
// Returns:
//   - []string: a copy of the calls, in order.
func (a *fakeApp) made() []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.Clone(a.calls)
}

// startRig runs a tray as gofi does, behind desktop.tray, on a private bus with a tray watcher.
// startRig waits until the item registers.
//
// Parameters:
//   - t: the test.
//   - first: the first snapshot the player publishes.
//
// Returns:
//   - *rig: the running tray.
func startRig(t *testing.T, first *playback.State) *rig {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	address := bustest.Start(t)
	r := &rig{
		cfg: settings.New(st, settings.Builtin()), watcher: &fakeWatcher{items: nil, mu: sync.Mutex{}},
		ctrl: &fakeCtrl{latest: *first, subs: map[chan playback.State]struct{}{}, calls: nil, mu: sync.Mutex{}},
		app:  &fakeApp{calls: nil, mu: sync.Mutex{}}, client: bustest.Dial(t, address),
		watcherConn: nil, signals: make(chan *dbus.Signal, 16), address: address,
	}

	r.startWatcher(t)

	require.NoError(t, r.client.AddMatchSignal(dbus.WithMatchInterface(menuInterface)))
	require.NoError(t, r.client.AddMatchSignal(dbus.WithMatchInterface(itemInterface)))
	r.client.Signal(r.signals)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	log := zerolog.Nop()
	shown := settings.NewBoolGate(r.cfg, settings.Tray)

	// The icon runs on a session of the test's private bus.
	session := bus.NewSession(func(context.Context) (*dbus.Conn, error) { return dbus.Connect(address) })
	t.Cleanup(func() { _ = session.Close() })

	go func() {
		followers.Supervise(ctx, r.ctrl, shown, New(session, r.ctrl, r.app, &log), &log)
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	r.waitRegistered(t, 1)

	return r
}

// startWatcher puts a tray watcher on the bus.
//
// Parameters:
//   - t: the test.
func (r *rig) startWatcher(t *testing.T) {
	t.Helper()

	r.watcherConn = bustest.Dial(t, r.address)
	require.NoError(t, r.watcherConn.Export(r.watcher, watcherPath, watcherName))

	reply, err := r.watcherConn.RequestName(watcherName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	require.Equal(t, dbus.RequestNameReplyPrimaryOwner, reply)
}

// waitRegistered waits until the watcher has n registrations.
//
// Parameters:
//   - t: the test.
//   - n: how many registrations to wait for.
func (r *rig) waitRegistered(t *testing.T, n int) {
	t.Helper()

	require.Eventually(t, func() bool { return len(r.watcher.registered()) == n }, waitTimeout, 5*time.Millisecond,
		"the item registers %d times", n)
}

// item returns the item as the test's connection sees it.
//
// Returns:
//   - dbus.BusObject: the item.
func (r *rig) item() dbus.BusObject {
	return r.client.Object(r.watcher.registered()[0], itemPath)
}

// menuObject returns the menu as the test's connection sees it.
//
// Returns:
//   - dbus.BusObject: the menu.
func (r *rig) menuObject() dbus.BusObject {
	return r.client.Object(r.watcher.registered()[0], menuPath)
}

// waitSignal waits for a signal of name from the tray.
//
// Parameters:
//   - t: the test.
//   - name: the signal's name.
func (r *rig) waitSignal(t *testing.T, name string) {
	t.Helper()

	timeout := time.After(waitTimeout)

	for {
		select {
		case signal := <-r.signals:
			if signal.Name == name {
				return
			}
		case <-timeout:
			require.Fail(t, "no signal "+name)
		}
	}
}

// TestTrayItem covers the item a tray shows, with its name, its icon and tooltip, and its menu.
func TestTrayItem(t *testing.T) {
	t.Parallel()

	first := playingState(playback.StatusPlaying)
	r := startRig(t, &first)

	assert.Equal(t, fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid()), r.watcher.registered()[0])

	name, err := r.item().GetProperty(itemInterface + ".IconName")
	require.NoError(t, err)
	assert.Equal(t, iconName, name.Value())

	var tip toolTip

	require.NoError(t, r.item().Call("org.freedesktop.DBus.Properties.Get", 0, itemInterface, "ToolTip").Store(&tip))
	assert.Equal(t, "Dissolved Girl\nMassive Attack · Mezzanine", tip.Description)
	assert.NotEmpty(t, tip.IconPixmap)

	var (
		revision uint32
		layout   menuLayout
	)

	require.NoError(t, r.menuObject().Call(menuInterface+".GetLayout", 0, int32(0), int32(-1), []string{}).
		Store(&revision, &layout))
	require.Len(t, layout.Children, 12)

	var header menuLayout

	require.NoError(t, layout.Children[0].Store(&header))
	assert.Equal(t, "Dissolved Girl", header.Properties["label"].Value())
	assert.Equal(t, false, header.Properties["enabled"].Value())

	// Each object describes its own interface, with its methods and properties, and the properties
	// interface.
	for _, object := range []struct {
		obj    dbus.BusObject
		iface  string
		method string
		prop   string
	}{
		{obj: r.item(), iface: itemInterface, method: "Activate", prop: "ToolTip"},
		{obj: r.menuObject(), iface: menuInterface, method: "GetLayout", prop: "Version"},
	} {
		var described string

		require.NoError(t, object.obj.Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&described))
		assert.Contains(t, described, `<interface name="`+object.iface+`">`)
		assert.Contains(t, described, `<method name="`+object.method+`">`)
		assert.Contains(t, described, `<property name="`+object.prop+`"`)
		assert.Contains(t, described, `<interface name="org.freedesktop.DBus.Properties">`)
	}
}

// TestTrayActions covers what the tray does:
//   - the menu's items.
//   - a click that opens the TUI.
//   - a middle click that plays or pauses.
//   - the wheel that changes the volume.
func TestTrayActions(t *testing.T) {
	t.Parallel()

	first := playingState(playback.StatusPlaying)
	r := startRig(t, &first)
	click := func(id int32) {
		require.NoError(t, r.menuObject().Call(menuInterface+".Event", 0, id, clicked, dbus.MakeVariant(""), uint32(0)).Err)
	}

	for _, id := range []int32{idToggle, idPrev, idNext, idShuffle, idRepeatOne, idTitle} {
		click(id)
	}

	require.NoError(t, r.item().Call(itemInterface+".SecondaryActivate", 0, int32(0), int32(0)).Err)
	require.NoError(t, r.item().Call(itemInterface+".Scroll", 0, int32(120), "vertical").Err)
	require.NoError(t, r.item().Call(itemInterface+".Scroll", 0, int32(-30), "Vertical").Err)
	require.NoError(t, r.item().Call(itemInterface+".Scroll", 0, int32(240), "horizontal").Err)

	assert.Equal(t, []string{
		"Toggle", "Prev", "Next", "SetShuffle false", "SetRepeat 2", "Toggle", "SetVolume 0.51", "SetVolume 0.50",
	}, r.ctrl.made())

	require.NoError(t, r.item().Call(itemInterface+".Activate", 0, int32(0), int32(0)).Err)
	require.NoError(t, r.item().Call(itemInterface+".ContextMenu", 0, int32(0), int32(0)).Err)
	click(idOpen)
	click(idQuit)
	assert.Equal(t, []string{"Raise", "Raise", "Quit"}, r.app.made())

	require.Error(t, r.menuObject().Call(menuInterface+".Event", 0, int32(99), clicked, dbus.MakeVariant(""), uint32(0)).Err)
}

// TestTrayFollows covers:
//   - a new snapshot, which signals the menu's new layout and the new tooltip.
//   - desktop.tray hides the item and shows it again.
//   - a tray that starts again, which the item registers with anew.
func TestTrayFollows(t *testing.T) {
	t.Parallel()

	first := playingState(playback.StatusPlaying)
	r := startRig(t, &first)

	paused := playingState(playback.StatusPaused)
	r.ctrl.publish(&paused)

	r.waitSignal(t, menuInterface+".LayoutUpdated")
	r.waitSignal(t, itemInterface+".NewToolTip")

	name := r.watcher.registered()[0]
	owned := func() bool {
		var has bool

		require.NoError(t, r.client.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&has))

		return has
	}

	_, err := r.cfg.Set(t.Context(), settings.TrayKey, []string{"false"})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return !owned() }, waitTimeout, 5*time.Millisecond, "the item hides")

	_, err = r.cfg.Set(t.Context(), settings.TrayKey, []string{"true"})
	require.NoError(t, err)
	r.waitRegistered(t, 2)
	assert.True(t, owned())

	_, err = r.watcherConn.ReleaseName(watcherName)
	require.NoError(t, err)

	r.startWatcher(t)
	r.waitRegistered(t, 3)
}

// TestTrayUpdateClosed covers a tray whose connection closed receiving a snapshot, such as when the
// bus daemon stopped. A new menu or tooltip that cannot be signaled is logged. Setting the tooltip
// does not panic, and emits nothing itself.
func TestTrayUpdateClosed(t *testing.T) {
	t.Parallel()

	conn := bustest.Dial(t, bustest.Start(t))
	first := playingState(playback.StatusPlaying)

	var buf bytes.Buffer

	log := zerolog.New(&buf).Level(zerolog.DebugLevel)
	ctrl := &fakeCtrl{latest: first, subs: map[chan playback.State]struct{}{}, calls: nil, mu: sync.Mutex{}}

	icon, err := newTray(t.Context(), conn, ctrl, &fakeApp{calls: nil, mu: sync.Mutex{}}, &log, &first)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	paused := playingState(playback.StatusPaused)

	assert.NotPanics(t, func() { icon.update(&paused) })
	assert.Contains(t, buf.String(), "could not send a bus signal")
}

// TestTrayLostBus covers a connection that closes under the tray, such as when the bus daemon
// stops. serve returns an error, so that its supervisor connects again.
func TestTrayLostBus(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	conn := bustest.Dial(t, address)
	client := bustest.Dial(t, address)
	first := playingState(playback.StatusPlaying)
	log := zerolog.Nop()
	ctrl := &fakeCtrl{latest: first, subs: map[chan playback.State]struct{}{}, calls: nil, mu: sync.Mutex{}}
	icon := New(nil, ctrl, &fakeApp{calls: nil, mu: sync.Mutex{}}, &log)
	states := make(chan playback.State, 1)
	done := make(chan error, 1)

	states <- first

	go func() { done <- icon.serve(t.Context(), conn, states) }()

	name := "org.kde.StatusNotifierItem-" + strconv.Itoa(os.Getpid()) + "-1"

	require.Eventually(t, func() bool {
		var has bool

		err := client.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&has)

		return err == nil && has
	}, waitTimeout, 5*time.Millisecond, "the item shows")

	require.NoError(t, conn.Close())

	select {
	case err := <-done:
		require.ErrorIs(t, err, bus.ErrLost)
	case <-time.After(waitTimeout):
		require.FailNow(t, "the tray went on without its bus")
	}
}

// TestWireSignatures covers the D-Bus signatures of the item's and the menu's structs, which godbus
// builds from the order of their fields. A reordered field fails here.
func TestWireSignatures(t *testing.T) {
	t.Parallel()

	for want, value := range map[string]any{
		"(iiay)":       pixmap{},
		"(sa(iiay)ss)": toolTip{},
		"(ia{sv}av)":   menuLayout{},
		"(ia{sv})":     menuProperties{},
		"(isvu)":       menuEvent{},
	} {
		assert.Equal(t, want, dbus.SignatureOf(value).String())
	}
}

// TestToolTipIsPlain covers a title that would be markup in a host that reads it, such as Plasma.
// Its control characters go and its lines stay, and each < shows but starts no tag.
func TestToolTipIsPlain(t *testing.T) {
	t.Parallel()

	item := &tray{}
	tip := item.toolTip("<a href=\"https://example.com\">Angel</a>\x1b\nMassive Attack")

	assert.Equal(t, "<\u200ba href=\"https://example.com\">Angel<\u200b/a> \nMassive Attack", tip.Description)
	assert.Equal(t, appCopy, tip.Title)
}
