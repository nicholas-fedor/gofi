// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// kinds returns the kind of each source gofi signs in to and plays from. A Jellyfin server sends
// the formats ffmpeg decodes as they are while ffmpeg is installed, and the first YouTube source
// that plays plays the links the commands name.
//
// Parameters:
//   - over: the end-to-end tests' addresses of plex.tv, SoundCloud and Google, or none.
//   - ff: ffmpeg, or nil when it is not installed.
//   - links: takes the YouTube source that plays links, or nil when nothing plays links.
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func kinds(over *e2eenv.Overrides, ff *ffmpeg.Decoder, links *youtube.LinkHolder) map[string]accounts.Kind {
	return map[string]accounts.Kind{
		accounts.KindSubsonic:   subsonic.Kind{},
		accounts.KindJellyfin:   jellyfin.Kind{Poll: accounts.SignInPoll, FFmpeg: ff != nil},
		accounts.KindPlex:       plex.Kind{TV: cmp.Or(over.PlexTV, plex.DefaultTV), Poll: accounts.SignInPoll},
		accounts.KindSoundCloud: soundcloud.Kind{Listen: soundcloud.ListenAddress, Base: over.SoundCloud},
		accounts.KindYouTube: youtube.Kind{
			Find: ytdlp.FindRunner, Links: links, Poll: 0,
			Ends: youtube.Endpoints{Google: over.Google, LoopbackMedia: over.LoopbackMedia},
		},
	}
}
