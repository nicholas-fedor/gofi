// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package bus

import (
	"bytes"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus/bustest"
)

// Names and paths the tests export and own.
const (
	// testName is the name the tests own.
	testName = "org.example.gofi.Test"
	// testFallback is the name owned once testName is taken.
	testFallback = "org.example.gofi.Test.instance2"
	// testPath is the object the tests export.
	testPath dbus.ObjectPath = "/org/example/gofi/Test"
	// testIface is the interface the tests export.
	testIface = "org.example.gofi.Test"
)

// TestOwnRelease covers owning the first name the bus grants, the fallback once another
// connection owns it, no name when both are taken, and a released name another connection can
// then own.
func TestOwnRelease(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	first, second := bustest.Dial(t, address), bustest.Dial(t, address)
	log := zerolog.Nop()

	owned, err := Own(t.Context(), first, testName, testFallback)
	require.NoError(t, err)
	assert.Equal(t, testName, owned)

	owned, err = Own(t.Context(), second, testName, testFallback)
	require.NoError(t, err)
	assert.Equal(t, testFallback, owned, "the fallback while the name is taken")

	_, err = Own(t.Context(), bustest.Dial(t, address), testName, testFallback)
	require.ErrorIs(t, err, ErrNameTaken)

	Release(t.Context(), first, testName, &log)

	owned, err = Own(t.Context(), second, testName)
	require.NoError(t, err)
	assert.Equal(t, testName, owned, "a released name is free again")

	require.NoError(t, first.Close())

	_, err = Own(t.Context(), first, testName)
	assert.Error(t, err, "a closed connection owns nothing")
}

// TestEmit covers a signal reaching a listener on the bus, and one a closed connection cannot
// send, which is logged and dropped.
func TestEmit(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	sender, listener := bustest.Dial(t, address), bustest.Dial(t, address)

	var logged bytes.Buffer

	log := zerolog.New(&logged).Level(zerolog.DebugLevel)

	require.NoError(t, listener.AddMatchSignal(dbus.WithMatchInterface(testIface)))

	signals := make(chan *dbus.Signal, 1)
	listener.Signal(signals)

	Emit(sender, testPath, testIface+".Changed", &log, "now")

	got := <-signals
	assert.Equal(t, testIface+".Changed", got.Name)
	assert.Equal(t, []any{"now"}, got.Body)
	assert.Empty(t, logged.String())

	require.NoError(t, sender.Close())
	Emit(sender, testPath, testIface+".Changed", &log, "later")
	assert.Contains(t, logged.String(), "could not send a bus signal")
}

// TestUnexport covers an interface taken off the connection, after which a call to it fails.
func TestUnexport(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	server, client := bustest.Dial(t, address), bustest.Dial(t, address)

	ping := map[string]any{"Ping": func() (string, *dbus.Error) { return "pong", nil }}
	require.NoError(t, server.ExportMethodTable(ping, testPath, testIface))

	var reply string

	obj := client.Object(server.Names()[0], testPath)
	require.NoError(t, obj.CallWithContext(t.Context(), testIface+".Ping", 0).Store(&reply))
	assert.Equal(t, "pong", reply)

	Unexport(server, testPath, testIface)

	assert.Error(t, obj.CallWithContext(t.Context(), testIface+".Ping", 0).Err, "the interface is gone")
}
