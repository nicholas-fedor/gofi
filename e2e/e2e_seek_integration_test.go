// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
)

// progressTime finds the elapsed time at the start of the player's progress row, before the
// bar's first cell.
var progressTime = regexp.MustCompile(`(\d+):(\d\d) [━●]`)

// elapsed reads the elapsed time the player's progress row shows.
//
// Parameters:
//   - screen: the screen rows.
//
// Returns:
//   - time.Duration: the elapsed time.
//   - bool: whether a progress row shows.
func elapsed(screen []string) (time.Duration, bool) {
	for _, row := range screen {
		match := progressTime.FindStringSubmatch(row)
		if match == nil {
			continue
		}

		minutes, _ := strconv.Atoi(match[1])
		seconds, _ := strconv.Atoi(match[2])

		return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second, true
	}

	return 0, false
}

// elapsedAtLeast returns a check that the progress row shows at least from, and less than to.
//
// Parameters:
//   - from: the least elapsed time.
//   - to: the time the elapsed time stays below.
//
// Returns:
//   - func([]string) bool: the check.
func elapsedAtLeast(from, to time.Duration) func(screen []string) bool {
	return func(screen []string) bool {
		at, ok := elapsed(screen)

		return ok && at >= from && at < to
	}
}

// TestSeekRemote covers seeking in a song from a Subsonic server, which streams forward only.
// shift+right reopens the song 30 seconds on with a byte range of its file. The position jumps
// there, and the song plays on from it.
func TestSeekRemote(t *testing.T) {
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
	tui.WaitForFunc(t, "Music Is Math playing", elapsedAtLeast(time.Second, 5*time.Second), screenTimeout)

	tui.Press("shift+right")
	tui.WaitForFunc(t, "the position after the seek", elapsedAtLeast(31*time.Second, 40*time.Second), screenTimeout)

	at, ok := elapsed(tui.Screen())
	require.True(t, ok)

	tui.WaitForFunc(t, "the song playing on", elapsedAtLeast(at+2*time.Second, time.Minute), screenTimeout)

	assert.NotEmpty(t, server.Ranges(), "the seek asked for part of the file")
}

// TestSeekRemoteTranscode covers seeking in a song from a Subsonic server whose file cannot be
// opened partway through by byte ranges: a FLAC file without a seek table. shift+right asks the
// server for an MP3 transcode from 30 seconds on, which it lists as the transcodeOffset
// extension. The position jumps there, and the song plays on from it.
func TestSeekRemoteTranscode(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)
	server.ServeFLAC()

	tui := startFull(t, passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, passphrase)
	})

	tui.Press("]")
	tui.WaitForFunc(t, "the server's albums", containsAll("source Navidrome ▾", "Geogaddi"), screenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Geogaddi", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Music Is Math playing", elapsedAtLeast(time.Second, 5*time.Second), screenTimeout)

	tui.Press("shift+right")
	tui.WaitForFunc(t, "the position after the seek", elapsedAtLeast(31*time.Second, 40*time.Second), screenTimeout)

	at, ok := elapsed(tui.Screen())
	require.True(t, ok)

	tui.WaitForFunc(t, "the song playing on", elapsedAtLeast(at+2*time.Second, time.Minute), screenTimeout)

	transcodes := server.Transcodes()
	require.NotEmpty(t, transcodes, "the seek asked for a transcode")
	assert.GreaterOrEqual(t, transcodes[0], 31, "from the seek's offset")
}
