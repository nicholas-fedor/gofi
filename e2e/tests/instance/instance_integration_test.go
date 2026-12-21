// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package instance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestCommandsWhileRunning covers the commands that change the database from a second process
// while gofi runs and holds the instance lock and the database writer. It also covers the
// commands that only read the database there:
//   - gofi source search takes a server out of search through the running gofi. Nothing is on
//     standard input, so no passphrase is asked for. The server's card says so at once, and a
//     search then queries the local files alone.
//   - gofi source list reads the change alongside the running gofi.
//   - gofi source test logs in with the credentials it reads from the secrets file itself, unlocked
//     with the passphrase on standard input, since credentials never cross the socket.
//   - gofi source remove changes credentials, so it is refused with a plain error that points to
//     the Sources view.
//   - gofi radio add adds a station the open Radio view lists at once, and gofi radio list reads
//     too.
//   - gofi local scan scans through the running gofi once its own startup rescan has ended.
//   - gofi local search reads the index.
func TestCommandsWhileRunning(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	station := stationtest.New()
	t.Cleanup(station.Close)

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
	})
	sb := tui.Term().Sandbox()

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the source cards", suite.ContainsAll("Sources 2 configured", "Navidrome ─ Subsonic", "in search"),
		suite.ScreenTimeout)

	out, err := sb.Run(t.Context(), "", "source", "search", "Navidrome", "off")
	require.NoError(t, err)
	assert.Equal(t, "Navidrome: not in search\n", out)

	tui.WaitFor(t, "not in search", suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "source", "list")
	require.NoError(t, err)
	assert.Regexp(t, `^Navidrome +subsonic +\S+ +\S+ +not in search\n$`, out)

	out, err = sb.Run(t.Context(), suite.Passphrase+"\n", "source", "test", "Navidrome")
	require.NoError(t, err)
	assert.Contains(t, out, "Navidrome works")

	out, err = sb.Run(t.Context(), "", "source", "remove", "Navidrome")
	require.Error(t, err)
	assert.Equal(t, "gofi: already running: remove sources from its Sources view, or quit it first\n", out)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitForFunc(t, "the local matches alone", suite.ContainsAll("1 of 1 source", "Local 8"), suite.ScreenTimeout)
	tui.Press("esc")

	tui.Press(terminal.ViewRadio)
	tui.WaitFor(t, "gofi › Radio", suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "radio", "add", "Groove Salad", station.URL())
	require.NoError(t, err)
	assert.Equal(t, "Added Groove Salad.\n", out)

	tui.WaitForFunc(t, "the station listed", suite.ContainsAll("Radio 1 station", "Groove Salad"), suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "radio", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Groove Salad")

	suite.WaitLog(t, sb, "rescanned the music folders", suite.WatchTimeout)

	out, err = sb.Run(t.Context(), "", "local", "scan")
	require.NoError(t, err)
	assert.Contains(t, out, ": 0 added, 0 updated, 0 removed, 0 failed", "the library is indexed already")

	out, err = sb.Run(t.Context(), "", "local", "search", "angel")
	require.NoError(t, err)
	assert.Contains(t, out, "Massive Attack - Angel (Mezzanine)")
}
