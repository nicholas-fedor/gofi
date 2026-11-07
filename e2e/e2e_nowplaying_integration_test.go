// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"testing"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
)

// TestNowPlayingDetails covers the details of the Now playing view on a seeded album, with
// Risingson played from Mezzanine's album detail:
//   - it sits second of the album's three tracks.
//   - its source is the local files.
//   - the output is the null sink the e2e build plays to, at the track's own 8 kHz. The default
//     rate of auto plays each track at its own rate.
func TestNowPlayingDetails(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("j", "enter")
	tui.WaitForFunc(t, "Risingson playing", containsAll("▶  2  Risingson", "0:01"), screenTimeout)

	tui.Press("o")
	tui.WaitForFunc(t, "the details", containsAll(
		"gofi › Now playing", "Mezzanine · 1998 · track 2 of 3", "Format      WAV · 8-bit · 8 kHz",
		"Source      Local", "Output      null · 8 kHz · float32",
	), screenTimeout)
}

// TestNowPlayingServerHost covers the Source line of a track from a Subsonic server: the
// server's name and the host of its address, without the scheme or the port. The fake server
// listens on the loopback address.
func TestNowPlayingServerHost(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := startFull(t, passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, passphrase)
	})

	tui.Press("]")
	tui.WaitForFunc(t, "the server's albums", containsAll("source Navidrome ▾", "Geogaddi"), screenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Geogaddi", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Music Is Math playing", containsAll("Music Is Math", "0:01"), screenTimeout)

	tui.Press("o")
	tui.WaitForFunc(t, "the server's details", containsAll(
		"gofi › Now playing", "Geogaddi · 2002 · track 1 of 2", "Source      Navidrome · 127.0.0.1",
	), screenTimeout)
}
