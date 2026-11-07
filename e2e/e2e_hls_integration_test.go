// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestHLSRadio covers a station that streams over HLS, added by its master playlist's address.
// It plays from the Radio view through the live player. The player shows the title its segments'
// ID3 tags give and the LIVE badge with the listening time. It also shows internet radio as the
// source, and the variant's codec and bitrate without ICY. The station's row fills in with what
// the playlist reported.
func TestHLSRadio(t *testing.T) {
	t.Parallel()

	station := stationtest.NewHLS()
	t.Cleanup(station.Close)

	tui := startFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		_, err := sb.Run(ctx, "", "radio", "add", "BBC Test", station.URL())

		return err
	})

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", containsAll("gofi › Radio", "BBC Test"), screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", containsAll(
		"Boards of Canada - Roygbiv", liveBadge, "listening", "● Internet radio", "MP3 · 128 kbps",
	), screenTimeout)

	assert.False(t, terminal.Contains(tui.Screen(), "MP3 · 128 kbps · ICY"), "an HLS station sends no ICY metadata")

	tui.WaitForFunc(t, "the station's details", func(screen []string) bool {
		row := rowWith(screen, "▶ BBC Test")

		return strings.Contains(row, "MP3") && strings.Contains(row, "128")
	}, screenTimeout)

	assert.Eventually(t, func() bool { return station.Loads() > 1 }, screenTimeout, 50*time.Millisecond,
		"the live playlist reloads as it plays")
}

// TestHLSRadioReconnects covers an HLS station whose segment fails and whose playlist is refused
// once after. The live player shows the reconnecting mark in place of the listening time while
// gofi loads the playlist again. It keeps the title on air and plays on once the station answers.
func TestHLSRadioReconnects(t *testing.T) {
	t.Parallel()

	station := stationtest.NewHLS()
	t.Cleanup(station.Close)

	tui := startFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		_, err := sb.Run(ctx, "", "radio", "add", "BBC Test", station.URL())

		return err
	})

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", containsAll("gofi › Radio", "BBC Test"), screenTimeout)

	station.DropOnce(3*time.Second, 1)

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", containsAll("Boards of Canada - Roygbiv", liveBadge, "listening"),
		screenTimeout)
	tui.WaitForFunc(t, "the reconnecting mark", containsAll("Boards of Canada - Roygbiv", liveBadge, "◐ reconnecting"),
		2*screenTimeout)
	tui.WaitForFunc(t, "the station back", func(screen []string) bool {
		return containsAll("Boards of Canada - Roygbiv", liveBadge, "listening")(screen) &&
			!terminal.Contains(screen, "reconnecting")
	}, screenTimeout)
}
