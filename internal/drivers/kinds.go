// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package drivers

import (
	"cmp"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Config is what the kinds of one gofi differ by. Its zero value gives kinds that reach the
// services' own addresses and find no yt-dlp, which is enough for what reads their declarations
// alone, such as the CLI reference and the TUI's fakes.
type Config struct {
	// Find looks for yt-dlp, as [ytdlp.FindRunner] does, or is nil when nothing signs in.
	Find func() (*ytdlp.Runner, error)
	// Articles returns the articles names sort without where gofi sorts a server's albums, or is
	// nil for the default list.
	Articles func() catalog.Articles
	// PlexTV is the address of a server with plex.tv's paths, or "" for plex.tv.
	PlexTV string
	// SoundCloud is the base URL of a server with SoundCloud's paths, or "" for SoundCloud.
	SoundCloud string
	// Listen is the loopback address a new SoundCloud sign-in listens on for the browser, or ""
	// for [auth.ListenAddress].
	Listen string
	// Google is the base URL of a server with Google's paths, or "" for Google.
	Google string
	// Poll is how long a sign-in that waits for approval sleeps between its checks, or 0 for
	// [accounts.SignInPoll].
	Poll time.Duration
	// LoopbackMedia lets YouTube's media come over plain http from the loopback address, where
	// the end-to-end tests serve it.
	LoopbackMedia bool
	// FFmpeg reports whether ffmpeg is installed, so a Jellyfin server also sends the formats
	// ffmpeg decodes as they are, such as ALAC and WavPack.
	FFmpeg bool
}

// Kinds returns the kind of each source gofi signs in to and plays from.
//
// Parameters:
//   - cfg: what the kinds differ by.
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func Kinds(cfg *Config) map[string]accounts.Kind {
	poll := cmp.Or(cfg.Poll, accounts.SignInPoll)

	return map[string]accounts.Kind{
		accounts.KindSubsonic:   subsonic.Kind{Articles: cfg.Articles},
		accounts.KindJellyfin:   jellyfin.Kind{Poll: poll, FFmpeg: cfg.FFmpeg},
		accounts.KindPlex:       plex.Kind{TV: cmp.Or(cfg.PlexTV, tv.DefaultTV), Poll: poll, Articles: cfg.Articles},
		accounts.KindSoundCloud: soundcloud.Kind{Listen: cmp.Or(cfg.Listen, auth.ListenAddress), Base: cfg.SoundCloud},
		accounts.KindYouTube: youtube.Kind{
			Find: cfg.Find,
			Ends: youtube.Endpoints{Google: cfg.Google, LoopbackMedia: cfg.LoopbackMedia},
		},
	}
}
