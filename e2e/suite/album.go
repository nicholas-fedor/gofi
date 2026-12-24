// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package suite

import (
	"testing"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// OpenAlbum opens the album under the cursor and waits until it lists its tracks.
//
// gofi ignores a key that acts on a track while the album lists none, and the album's name shows before
// its tracks do.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi, on its albums.
//   - album: the title of the album under the cursor.
//   - first: the title of the album's first track.
func OpenAlbum(t *testing.T, tui *harness.TUI, album, first string) {
	t.Helper()

	tui.Press("enter")
	tui.WaitForFunc(t, "the tracks of "+album, ContainsAll("gofi › Albums › "+album, "1  "+first), ScreenTimeout)
}

// PlayAlbum opens the album under the cursor, plays it from its first track, and waits until that track
// has played for a second.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi, on its albums.
//   - album: the title of the album under the cursor.
//   - first: the title of the album's first track.
func PlayAlbum(t *testing.T, tui *harness.TUI, album, first string) {
	t.Helper()

	OpenAlbum(t, tui, album, first)

	tui.Press("enter")
	tui.WaitForFunc(t, first+" playing", TrackPlaying(1, first), ScreenTimeout)
}
