// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// youtubeDisplay is what the TUI calls a YouTube source named after its kind.
const youtubeDisplay = "YouTube"

// youtubeName returns what the TUI calls a YouTube source: YouTube for a source named after its
// kind in any case, as gofi source add youtube names it, so the sidebar, the source menu, the
// search groups and the Sources view agree with the player's source line. A name the user chose
// stays as it is.
//
// Parameters:
//   - name: the account's name.
//
// Returns:
//   - string: the display name.
func youtubeName(name string) string {
	if strings.EqualFold(name, accounts.KindYouTube) {
		return youtubeDisplay
	}

	return name
}

// videoSource reports whether a source's tracks are videos, as a YouTube source's are, by the
// kind its key starts with, as [accounts.Account.Key] makes it.
//
// Parameters:
//   - key: the source's key, such as youtube:4.
//
// Returns:
//   - bool: whether the source plays videos.
func videoSource(key string) bool {
	kind, _, _ := strings.Cut(key, ":")

	return kind == accounts.KindYouTube
}

// postedSource reports whether a source's tracks are posted by its users, as YouTube's videos and
// SoundCloud's tracks are, by the kind its key starts with, so a search's row names the user who
// posted a track, which the track holds as its artist, where another source's names its album.
//
// Parameters:
//   - key: the source's key, such as soundcloud:4.
//
// Returns:
//   - bool: whether users post the source's tracks.
func postedSource(key string) bool {
	kind, _, _ := strings.Cut(key, ":")

	return kind == accounts.KindYouTube || kind == accounts.KindSoundCloud
}
