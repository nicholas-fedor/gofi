// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package sources_test

import (
	"context"
	"testing"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// TestSubsonicSource covers a music server added headless:
//   - the search lists its matches beside the local ones.
//   - ] switches the Albums tab to it.
//   - the songs of the album opened there stream and play.
//   - the Now playing view names the playing song's format with the bitrate the server reports.
func TestSubsonicSource(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: nil, Width: 80, Height: 24, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitForFunc(t, "both groups", suite.ContainsAll("2 of 2 sources", "Local 8", "Navidrome 1"), suite.ScreenTimeout)

	tui.Press("esc", "esc", "]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("Navidrome ▾", "Geogaddi", "Heligoland"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Geogaddi", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "a streamed song playing", suite.ContainsAll("Music Is Math", "Dawn Chorus", "0:01"), suite.ScreenTimeout)

	tui.Snapshot("subsonic-playing")

	tui.Press("o")
	tui.WaitForFunc(t, "the song's format", suite.ContainsAll("gofi › Now playing", "Format", "WAV · 64 kbps"), suite.ScreenTimeout)
}
