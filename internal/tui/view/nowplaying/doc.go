// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package nowplaying is the Now playing view, which shows the current track large in the main
// panel's place:
//   - its cover.
//   - its title, artist and album with where it sits on the album.
//   - its format, ReplayGain, source and the audio output.
//   - how the scrobbler stands with it.
//   - the entries that play next.
//
// It draws from the playback state and what its caller names beside it, and its keys open and
// close it.
package nowplaying
