// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"encoding/xml"
	"maps"
	"slices"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestIntrospection covers the introspection data, which must list exactly the methods the
// tables export and the properties the maps hold, with their D-Bus types, and which clients
// read from the object.
func TestIntrospection(t *testing.T) {
	t.Parallel()

	var node introspect.Node
	require.NoError(t, xml.Unmarshal([]byte(introspection), &node))

	srv := &server{ctrl: nil, conn: nil, log: nopLog(), now: nil}
	methods := map[string]map[string]any{
		ifaceRoot:   srv.rootMethods(t.Context()),
		ifacePlayer: srv.playerMethods(t.Context()),
		ifaceProps:  srv.propertyMethods(t.Context()),
	}
	props := map[string]map[string]dbus.Variant{
		ifaceRoot:   rootProps(nil),
		ifacePlayer: playerProps(song(playback.StatusPlaying, 0)),
	}

	for _, iface := range node.Interfaces {
		if iface.Name == ifaceIntrospect {
			continue
		}

		names := make([]string, 0, len(iface.Methods))
		for _, method := range iface.Methods {
			names = append(names, method.Name)
		}

		assert.ElementsMatch(t, slices.Collect(maps.Keys(methods[iface.Name])), names, iface.Name)

		types := make(map[string]string, len(iface.Properties))
		for _, prop := range iface.Properties {
			types[prop.Name] = prop.Type

			if prop.Name == "Position" {
				require.Len(t, prop.Annotations, 1)
				assert.Equal(t, "false", prop.Annotations[0].Value, "the position is never in PropertiesChanged")
			}
		}

		want := make(map[string]string, len(props[iface.Name]))
		for name, value := range props[iface.Name] {
			want[name] = value.Signature().String()
		}

		assert.Equal(t, want, types, iface.Name)
	}

	f := startPlayer(t, song(playback.StatusPlaying, 0))

	var data string
	require.NoError(t, f.call(t, ifaceIntrospect+".Introspect").Store(&data))
	assert.Equal(t, introspection, data)
}
