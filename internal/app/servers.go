// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// kinds returns the kind of each music server gofi signs in to and plays from. A Jellyfin server
// sends the formats ffmpeg decodes as they are while ffmpeg is installed.
//
// Parameters:
//   - tv: plex.tv's address, or "" for [plex.DefaultTV].
//   - ff: ffmpeg, or nil when it is not installed.
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func kinds(tv string, ff *ffmpeg.Decoder) map[string]accounts.Kind {
	return map[string]accounts.Kind{
		accounts.KindSubsonic: subsonic.Kind{},
		accounts.KindJellyfin: jellyfin.Kind{Poll: accounts.SignInPoll, FFmpeg: ff != nil},
		accounts.KindPlex:     plex.Kind{TV: cmp.Or(tv, plex.DefaultTV), Poll: accounts.SignInPoll},
	}
}
