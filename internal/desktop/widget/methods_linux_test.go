// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"bytes"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWidgetMethods covers each method of gofi serve's object reaching the controller or gofi
// serve. A position or a volume past either end is taken as the nearest end, infinity included.
// A repeat mode it does not take is refused.
func TestWidgetMethods(t *testing.T) {
	t.Parallel()

	first := playingAt(0)
	r := startRig(t, &first, true)

	calls := []struct {
		args   []any
		method string
	}{
		{method: "Toggle", args: nil},
		{method: "Next", args: nil},
		{method: "Previous", args: nil},
		{method: "SetPosition", args: []any{90_500.0}},
		{method: "SetPosition", args: []any{-5.0}},
		{method: "SetPosition", args: []any{math.Inf(1)}},
		{method: "SetVolume", args: []any{0.55}},
		{method: "SetVolume", args: []any{1.5}},
		{method: "SetVolume", args: []any{math.NaN()}},
		{method: "SetShuffle", args: []any{true}},
		{method: "SetRepeat", args: []any{"one"}},
		{method: "Open", args: nil},
		{method: "Quit", args: nil},
	}

	for _, call := range calls {
		require.NoError(t, r.object().Call(BusName+"."+call.method, 0, call.args...).Err, call.method)
	}

	assert.Equal(t, []string{
		"Toggle", "Next", "Prev", "Seek " + (90*time.Second + 500*time.Millisecond).String(), "Seek 0s",
		"Seek " + time.Duration(math.MaxInt64).String(),
		"SetVolume 0.55", "SetVolume 1.00", "SetVolume 0.00", "SetShuffle true", "SetRepeat one",
	}, r.ctrl.made())
	assert.Equal(t, []string{"Raise", "Quit"}, r.app.made())

	assertError(t, r.object().Call(BusName+".SetRepeat", 0, "sometimes").Err, errInvalidArgs)
}

// TestWidgetMethodsStandalone covers Open and Quit in a gofi that runs its own TUI, which refuses
// them.
func TestWidgetMethodsStandalone(t *testing.T) {
	t.Parallel()

	first := playingAt(0)
	r := startRig(t, &first, false)

	assert.False(t, r.snapshot(t).CanQuit)

	for _, method := range []string{"Open", "Quit"} {
		assertError(t, r.object().Call(BusName+"."+method, 0).Err, errNotSupported)
	}
}

// assertError checks that a call failed with a D-Bus error of a name.
func assertError(t *testing.T, err error, name string) {
	t.Helper()

	var dbusErr dbus.Error

	require.ErrorAs(t, err, &dbusErr, "%v", err)
	assert.Equal(t, name, dbusErr.Name)
}

// TestMethodFails covers a command that fails, whose failure the caller hears of without its
// detail, which the log keeps.
func TestMethodFails(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	calls := methods{w: newWidget(t, &fakeCtrl{err: errBoom, states: nil, calls: nil, mu: sync.Mutex{}}, &buf)}

	failed := calls.Toggle()
	require.NotNil(t, failed)
	assert.Equal(t, "org.freedesktop.DBus.Error.Failed", failed.Name)
	assert.NotContains(t, failed.Error(), errBoom.Error(), "the client hears no detail")
	assert.Contains(t, buf.String(), errBoom.Error(), "the log keeps it")
}

// TestPing covers a ping of the object, which a running gofi answers. The widget's Start gofi
// button sends it to have D-Bus start gofi.
func TestPing(t *testing.T) {
	t.Parallel()

	first := playingAt(0)
	r := startRig(t, &first, true)

	require.NoError(t, r.object().Call("org.freedesktop.DBus.Peer.Ping", 0).Err)
}
