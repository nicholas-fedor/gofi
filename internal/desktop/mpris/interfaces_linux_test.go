// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"encoding/xml"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestIntrospection covers the description clients read from the player object. It lists the
// methods the spec names on each interface and every property a read returns, the extension's
// among them, with its D-Bus type. The properties clients can write have the access "readwrite",
// Position is never in PropertiesChanged, and Seeked has the position as its argument.
func TestIntrospection(t *testing.T) {
	t.Parallel()

	st := song(playback.StatusPlaying, 0)
	f := startPlayer(t, st)

	var data string

	require.NoError(t, f.call(t, ifaceIntrospect+".Introspect").Store(&data))

	var node introspect.Node

	require.NoError(t, xml.Unmarshal([]byte(data), &node))

	ifaces := make(map[string]introspect.Interface, len(node.Interfaces))
	for _, iface := range node.Interfaces {
		ifaces[iface.Name] = iface
	}

	methods := map[string][]string{
		ifaceRoot:   {"Quit", "Raise"},
		ifacePlayer: {"Next", "OpenUri", "Pause", "Play", "PlayPause", "Previous", "Seek", "SetPosition", "Stop"},
		ifaceProps:  {"Get", "GetAll", "Set"},
	}

	for iface, want := range methods {
		got := make([]string, 0, len(want))
		for _, method := range ifaces[iface].Methods {
			got = append(got, method.Name)
		}

		assert.ElementsMatch(t, want, got, iface)
	}

	writable := map[string]bool{propLoop: true, propRate: true, propShuffle: true, propVolume: true}

	for iface, props := range map[string]map[string]string{
		ifaceRoot:     typesOf(rootProps(nil)),
		ifacePlayer:   typesOf(playerProps(st)),
		extensionName: typesOf(extension(st, &anchor{}, nil)),
	} {
		got := make(map[string]string, len(props))

		for _, prop := range ifaces[iface].Properties {
			got[prop.Name] = prop.Type

			access := "read"
			if writable[prop.Name] {
				access = "readwrite"
			}

			assert.Equal(t, access, prop.Access, prop.Name)

			if prop.Name == propPosition {
				require.Len(t, prop.Annotations, 1)
				assert.Equal(t, introspect.Annotation{Name: emitsNever, Value: "false"}, prop.Annotations[0],
					"the position is never in PropertiesChanged")
			}
		}

		assert.Equal(t, props, got, iface)
	}

	require.Len(t, ifaces[ifacePlayer].Signals, 1)
	assert.Equal(t, "Seeked", ifaces[ifacePlayer].Signals[0].Name)
	assert.Equal(t, []introspect.Arg{{Name: "Position", Type: "x", Direction: ""}}, ifaces[ifacePlayer].Signals[0].Args)
}

// typesOf returns each property's D-Bus type.
//
// Parameters:
//   - props: the properties, as a read answers them.
//
// Returns:
//   - map[string]string: each property's type signature, by name.
func typesOf(props map[string]dbus.Variant) map[string]string {
	types := make(map[string]string, len(props))
	for name, value := range props {
		types[name] = value.Signature().String()
	}

	return types
}
