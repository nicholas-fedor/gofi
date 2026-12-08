// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e && linux

package instance_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// notifications is a notification service on a private bus that hands on each summary and body
// it is asked to show. Its exported methods are its D-Bus methods.
type notifications struct {
	// shown receives the summary and body of each notification, joined by a newline.
	shown chan string
}

// Names of the desktop services the test talks to.
const (
	// mprisName is gofi's MPRIS bus name.
	mprisName = "org.mpris.MediaPlayer2.gofi"
	// mprisPath is the MPRIS object path.
	mprisPath dbus.ObjectPath = "/org/mpris/MediaPlayer2"
	// playerIface is the MPRIS player interface.
	playerIface = "org.mpris.MediaPlayer2.Player"
	// notifyName is the notification service's bus name.
	notifyName = "org.freedesktop.Notifications"
	// gofiName is gofi's own bus name and the interface of its extension beside MPRIS, which the
	// Plasma widget reads.
	gofiName = "com.nickfedor.Gofi1"
)

// GetCapabilities reports a service that reads no markup.
//
// Returns:
//   - []string: the capabilities.
//   - *dbus.Error: always nil.
func (*notifications) GetCapabilities() ([]string, *dbus.Error) {
	return []string{"body"}, nil
}

// Notify hands on a notification.
//
// Parameters:
//   - summary: the title line.
//   - body: the body.
//
// Returns:
//   - uint32: the notification ID.
//   - *dbus.Error: always nil.
func (n *notifications) Notify(
	_ string, _ uint32, _, summary, body string, _ []string, _ map[string]dbus.Variant, _ int32,
) (uint32, *dbus.Error) {
	n.shown <- summary + "\n" + body

	return 1, nil
}

// TestDesktopIntegrations covers gofi on a session bus:
//   - it takes the MPRIS name and shows the track it plays.
//   - MPRIS commands drive it.
//   - each new track shows a desktop notification.
//   - gofi's own name reaches the player, whose extension lists what plays next, as the Plasma
//     widget reads them, and drives it.
//   - quitting gives the names back.
func TestDesktopIntegrations(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	client := bustest.Dial(t, address)

	service := &notifications{shown: make(chan string, 8)}
	require.NoError(t, client.Export(service, "/org/freedesktop/Notifications", notifyName))

	_, err := client.RequestName(notifyName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: []string{"DBUS_SESSION_BUS_ADDRESS=" + address},
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	waitOwned(t, client, true)

	suite.PlayMezzanine(t, tui)

	player := client.Object(mprisName, mprisPath)
	waitProperty(t, player, "PlaybackStatus", "Playing")

	meta, ok := property(t, player, "Metadata").(map[string]dbus.Variant)
	require.True(t, ok)
	assert.Equal(t, "Angel", meta["xesam:title"].Value())
	assert.Equal(t, []string{"Massive Attack"}, meta["xesam:artist"].Value())
	link, ok := meta["xesam:url"].Value().(string)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(link, "file:///"), "a local file has its file URL")

	assert.Equal(t, "Angel · Massive Attack\nMezzanine · 1998", next(t, service.shown))

	require.NoError(t, player.CallWithContext(t.Context(), playerIface+".Next", 0).Err)
	tui.WaitForFunc(t, "Risingson playing", suite.ContainsAll("Now playing", "Risingson"), suite.ScreenTimeout)
	assert.Equal(t, "Risingson · Massive Attack\nMezzanine · 1998", next(t, service.shown))

	gofi := client.Object(gofiName, mprisPath)
	require.Eventually(t, func() bool {
		var titles dbus.Variant

		err := gofi.CallWithContext(t.Context(), "org.freedesktop.DBus.Properties.Get", 0, gofiName,
			"UpNextTitles").Store(&titles)

		up, ok := titles.Value().([]string)

		return err == nil && ok && len(up) > 0 && up[0] == "Teardrop"
	}, suite.ScreenTimeout, 10*time.Millisecond, "the extension lists Teardrop up next")

	var canRaise dbus.Variant

	require.NoError(t, gofi.CallWithContext(t.Context(), "org.freedesktop.DBus.Properties.Get", 0,
		"org.mpris.MediaPlayer2", "CanRaise").Store(&canRaise))
	assert.Equal(t, false, canRaise.Value(), "a gofi with its own TUI does not open another")

	require.NoError(t, player.CallWithContext(t.Context(), playerIface+".Pause", 0).Err)
	waitProperty(t, player, "PlaybackStatus", "Paused")

	require.NoError(t, gofi.CallWithContext(t.Context(), playerIface+".PlayPause", 0).Err)
	waitProperty(t, player, "PlaybackStatus", "Playing")

	tui.Close()
	waitOwned(t, client, false)
}

// property reads a property of the MPRIS player.
//
// Parameters:
//   - t: the test.
//   - player: the player object.
//   - name: the property name.
//
// Returns:
//   - any: the value.
func property(t *testing.T, player dbus.BusObject, name string) any {
	t.Helper()

	var value dbus.Variant
	require.NoError(t, player.CallWithContext(t.Context(), "org.freedesktop.DBus.Properties.Get", 0,
		playerIface, name).Store(&value))

	return value.Value()
}

// waitProperty waits until a property of the MPRIS player has a value.
//
// Parameters:
//   - t: the test.
//   - player: the player object.
//   - name: the property name.
//   - want: the value.
func waitProperty(t *testing.T, player dbus.BusObject, name string, want any) {
	t.Helper()

	require.Eventually(t, func() bool { return property(t, player, name) == want }, suite.ScreenTimeout,
		10*time.Millisecond, "%s is %v", name, want)
}

// waitOwned waits until gofi has taken its MPRIS name, or until it has given it back.
//
// Parameters:
//   - t: the test.
//   - client: a connection to the bus.
//   - owned: whether to wait for the name to be owned.
func waitOwned(t *testing.T, client *dbus.Conn, owned bool) {
	t.Helper()

	require.Eventually(t, func() bool {
		var has bool
		require.NoError(t, client.BusObject().CallWithContext(t.Context(),
			"org.freedesktop.DBus.NameHasOwner", 0, mprisName).Store(&has))

		return has == owned
	}, suite.ScreenTimeout, 10*time.Millisecond)
}

// next waits for the next notification.
//
// Parameters:
//   - t: the test.
//   - shown: the notifications.
//
// Returns:
//   - string: the summary and body, joined by a newline.
func next(t *testing.T, shown <-chan string) string {
	t.Helper()

	select {
	case text := <-shown:
		return text
	case <-time.After(suite.ScreenTimeout):
		require.FailNow(t, "no notification")

		return ""
	}
}
