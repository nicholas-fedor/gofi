// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package radio_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/directorytest"
	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// clickPoll is how often the test looks for the click at the fake directory.
const clickPoll = 100 * time.Millisecond

// TestRadioBrowser covers a station found in radio-browser.info while gofi runs:
//   - gofi radio browse lists the countries, and gofi radio search the stations with a short ID,
//     each request with gofi's User-Agent.
//   - "gofi radio add --from-browser" adds one through the running gofi. Its Radio view lists
//     the station at once with the genre its tags make.
//   - playing it sends the directory one click, which pausing and resuming do not repeat.
//   - searching and adding send no click.
func TestRadioBrowser(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	listed := directorytest.Stations()
	listed[0].ResolvedURL = station.URL()

	directory := directorytest.New(t, listed)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: []string{e2eenv.RadioBrowserEnv + "=" + directory.URL()},
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	sb := tui.Term().Sandbox()

	out, err := sb.Run(t.Context(), "", "radio", "browse", "countries")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^FR +France +2$`, out)

	out, err = sb.Run(t.Context(), "", "radio", "search", "groove")
	require.NoError(t, err)
	assert.Regexp(t, `SomaFM Groove Salad +MP3 +128 kbps +US +ambient, chillout, downtempo +960e57c5\n`, out)

	tui.Press(terminal.ViewRadio)
	tui.WaitFor(t, "gofi › Radio", suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "radio", "add", "--from-browser", "960e57c5", "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Added Groove Salad.\n", out)

	tui.WaitForFunc(t, "the station listed", func(screen []string) bool {
		return suite.ContainsAll("Radio 1 station")(screen) && strings.Contains(rowWith(screen, "Groove Salad"), "ambient")
	}, suite.ScreenTimeout)

	assert.Zero(t, directory.Clicks(directorytest.GrooveSalad), "a search and an add count no play")

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", suite.ContainsAll("Bonobo - Kerala", liveBadge, "listening"), suite.ScreenTimeout)

	require.Eventually(t, func() bool { return directory.Clicks(directorytest.GrooveSalad) == 1 },
		suite.ScreenTimeout, clickPoll, "playing the station tells the directory")

	_, err = sb.Run(t.Context(), "", "pause")
	require.NoError(t, err)

	out, err = sb.Run(t.Context(), "", "status")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(out, "paused  "), out)

	_, err = sb.Run(t.Context(), "", "resume")
	require.NoError(t, err)

	// A resume opens the station anew, and the status reads loading until it plays.
	require.Eventually(t, func() bool {
		out, err = sb.Run(t.Context(), "", "status")

		return err == nil && strings.HasPrefix(out, "playing  ")
	}, suite.ScreenTimeout, clickPoll, "the station plays again")

	assert.Never(t, func() bool { return directory.Clicks(directorytest.GrooveSalad) > 1 }, time.Second, clickPoll,
		"pausing and resuming start nothing")

	for _, req := range directory.Requests() {
		assert.True(t, strings.HasPrefix(req.UserAgent, "gofi/"), req.UserAgent)
	}
}
