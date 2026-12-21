// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"bytes"
	"encoding/xml"
	"errors"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
)

// pinger is an object with one method.
type pinger struct{}

// Ping answers pong.
//
// Returns:
//   - string: pong.
//   - *dbus.Error: always nil.
func (pinger) Ping() (string, *dbus.Error) {
	return "pong", nil
}

// TestExport covers an object put on the bus with its interfaces. Clients see the methods of the
// interface with a value, the properties served apart, and one description of them all. Taking it
// back leaves nothing a client can call, and the connection keeps its other objects.
func TestExport(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	server, client := bustest.Dial(t, address), bustest.Dial(t, address)

	props, err := prop.Export(server, testPath, prop.Map{testIface: {
		"Answer": {Value: int32(42), Writable: false, Emit: prop.EmitFalse, Callback: nil},
	}})
	require.NoError(t, err)

	undo, err := Export(server, testPath,
		Interface{Value: nil, Renamed: nil, Introspection: prop.IntrospectData},
		Interface{Value: pinger{}, Renamed: nil, Introspection: introspect.Interface{
			Name: testIface, Methods: introspect.Methods(pinger{}), Signals: nil,
			Properties: props.Introspection(testIface), Annotations: nil,
		}},
	)
	require.NoError(t, err)

	obj := client.Object(server.Names()[0], testPath)

	var reply string

	require.NoError(t, obj.CallWithContext(t.Context(), testIface+".Ping", 0).Store(&reply))
	assert.Equal(t, "pong", reply)

	var described string

	require.NoError(t, obj.CallWithContext(t.Context(), ifaceIntrospectable+".Introspect", 0).Store(&described))

	var node introspect.Node

	require.NoError(t, xml.Unmarshal([]byte(described), &node))

	names := make([]string, 0, len(node.Interfaces))
	for _, iface := range node.Interfaces {
		names = append(names, iface.Name)

		if iface.Name == testIface {
			require.Len(t, iface.Methods, 1)
			assert.Equal(t, "Ping", iface.Methods[0].Name)
			require.Len(t, iface.Properties, 1)
			assert.Equal(t, "Answer", iface.Properties[0].Name)
			assert.Equal(t, "i", iface.Properties[0].Type)
			assert.Equal(t, "read", iface.Properties[0].Access)
		}
	}

	// godbus describes the Peer interface it answers for every object.
	assert.Equal(t, []string{
		ifaceIntrospectable, "org.freedesktop.DBus.Properties", testIface, "org.freedesktop.DBus.Peer",
	}, names)

	undo()

	require.Error(t, obj.CallWithContext(t.Context(), testIface+".Ping", 0).Err, "the methods are gone")
	require.Error(t, obj.CallWithContext(t.Context(), "org.freedesktop.DBus.Properties.Get", 0, testIface, "Answer").Err,
		"the properties are gone")
	assert.True(t, server.Connected())
}

// TestExportRenamed covers a method served under another name on the bus than its Go name, which
// the description gives too.
func TestExportRenamed(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	server, client := bustest.Dial(t, address), bustest.Dial(t, address)

	undo, err := Export(server, testPath, Interface{
		Value: pinger{}, Renamed: map[string]string{"Ping": "Echo"},
		Introspection: introspect.Interface{
			Name: testIface, Methods: introspect.Methods(pinger{}), Signals: nil, Properties: nil, Annotations: nil,
		},
	})
	require.NoError(t, err)
	t.Cleanup(undo)

	obj := client.Object(server.Names()[0], testPath)

	var reply string

	require.NoError(t, obj.CallWithContext(t.Context(), testIface+".Echo", 0).Store(&reply))
	assert.Equal(t, "pong", reply)
	require.Error(t, obj.CallWithContext(t.Context(), testIface+".Ping", 0).Err, "the Go name is not on the bus")

	var described string

	require.NoError(t, obj.CallWithContext(t.Context(), ifaceIntrospectable+".Introspect", 0).Store(&described))
	var node introspect.Node

	require.NoError(t, xml.Unmarshal([]byte(described), &node))

	for _, iface := range node.Interfaces {
		if iface.Name == testIface {
			require.Len(t, iface.Methods, 1)
			assert.Equal(t, "Echo", iface.Methods[0].Name, "the description names the method as the bus does")
		}
	}
}

// TestExportRefused covers an object at a path godbus refuses, which puts nothing on the bus.
func TestExportRefused(t *testing.T) {
	t.Parallel()

	conn := bustest.Dial(t, bustest.Start(t))

	undo, err := Export(conn, "not a path", Interface{Value: pinger{}, Renamed: nil, Introspection: introspect.Interface{
		Name: testIface, Methods: nil, Signals: nil, Properties: nil, Annotations: nil,
	}})
	require.Error(t, err)
	assert.Nil(t, undo)
}

// TestEmit covers a listener on the bus receiving a signal, and a signal a closed connection cannot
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

	unexport(server, testPath, testIface)

	assert.Error(t, obj.CallWithContext(t.Context(), testIface+".Ping", 0).Err, "the interface is gone")
}

// TestFailed covers the answer to a failed method. The client reads that gofi could not do it, with
// none of the failure's detail. The log keeps the detail and the method.
func TestFailed(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	answer := Failed(errors.New("open /home/someone/secret.flac: broken"), "Next", &log)

	assert.Equal(t, failedName, answer.Name)
	assert.Equal(t, []any{failedCopy}, answer.Body)
	assert.NotContains(t, answer.Error(), "secret")
	assert.Contains(t, logged.String(), "secret.flac")
	assert.Contains(t, logged.String(), `"method":"Next"`)
}
