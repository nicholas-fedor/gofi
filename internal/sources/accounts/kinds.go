// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import "strings"

// PlaysVideos reports whether a source's tracks are videos, as a YouTube source's are, by the
// kind its key starts with, as [Account.Key] makes it.
//
// Parameters:
//   - key: the source's key, such as youtube:4.
//
// Returns:
//   - bool: whether the source plays videos.
func PlaysVideos(key string) bool {
	return kindOf(key) == KindYouTube
}

// UserPosted reports whether a source's tracks are posted by its users, as YouTube's videos and
// SoundCloud's tracks are, by the kind its key starts with, so the user who posted a track, which
// the track holds as its artist, can stand where another source's track names its album.
//
// Parameters:
//   - key: the source's key, such as soundcloud:4.
//
// Returns:
//   - bool: whether users post the source's tracks.
func UserPosted(key string) bool {
	kind := kindOf(key)

	return kind == KindYouTube || kind == KindSoundCloud
}

// kindOf returns the kind a source's key starts with, the part before its colon.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: the kind, or the whole key when it has no colon.
func kindOf(key string) string {
	kind, _, _ := strings.Cut(key, ":")

	return kind
}
