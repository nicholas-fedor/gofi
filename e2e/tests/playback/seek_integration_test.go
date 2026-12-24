// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package playback_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// TestSeekRemote covers seeking in a song from a Subsonic server, which streams forward only.
// shift+right reopens the song 30 seconds on with a byte range of its file. The position jumps
// there, and the song plays on from it.
func TestSeekRemote(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	seekRemote(t, server)

	assert.NotEmpty(t, server.Ranges(), "the seek asked for part of the file")
}

// TestSeekRemoteTranscode covers seeking in a song from a Subsonic server whose file cannot be
// opened partway through by byte ranges.
//
// That is a FLAC file without a seek table. shift+right asks the server for an MP3 transcode from
// 30 seconds on, which it supports through the transcodeOffset extension, and the song plays on
// from there.
func TestSeekRemoteTranscode(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)
	server.ServeFLAC()

	seekRemote(t, server)

	transcodes := server.Transcodes()
	require.NotEmpty(t, transcodes, "the seek asked for a transcode")
	assert.GreaterOrEqual(t, transcodes[0], 31, "from the seek's offset")
}

// seekRemote plays the newest album of a music server, seeks 30 seconds on with shift+right, and waits
// until the song plays on from there.
//
// Parameters:
//   - t: the test.
//   - server: the server.
func seekRemote(t *testing.T, server *subsonictest.Fake) {
	t.Helper()

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
	})

	tui.Press("]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("source Navidrome ▾", "Geogaddi"), suite.ScreenTimeout)

	suite.PlayAlbum(t, tui, "Geogaddi", "Music Is Math")

	tui.Press("shift+right")
	tui.WaitForFunc(t, "the position after the seek", suite.ElapsedAtLeast(31*time.Second, 40*time.Second), suite.ScreenTimeout)

	at, ok := suite.Elapsed(tui.Term().Screen())
	require.True(t, ok)

	tui.WaitForFunc(t, "the song playing on", suite.ElapsedAtLeast(at+2*time.Second, time.Minute), suite.ScreenTimeout)
}
