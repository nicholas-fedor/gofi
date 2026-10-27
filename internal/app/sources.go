// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"net/http"
	"os"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/podcast"
	"github.com/nicholas-fedor/gofi/internal/source/radio"
	"github.com/nicholas-fedor/gofi/internal/source/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/source/roster"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// playerSources are what the player plays from, registered before the TUI takes the terminal,
// and what the radio source reports.
type playerSources struct {
	// creds is the secrets store startup opened, or nil.
	creds secrets.Store
	// registry opens the queue's items from every source.
	registry *source.Registry
	// pods are the podcasts.
	pods *podcasts.Library
	// links holds the YouTube source that plays the links the commands name.
	links *youtube.LinkHolder
	// directory is the radio-browser.info client, which finds its servers at its first request.
	directory *browser.Client
	// picks are the stations played from Browse without being added.
	picks *stations.Picks
	// kinds sign in to the music servers and build them, by kind.
	kinds map[string]accounts.Kind
	// http is the HTTP client the sources and the keepers share, with its connections.
	http *http.Client
	// conns are the music servers and the YouTube and SoundCloud sources the user added.
	conns roster.Connections
}

// registerSources registers every source the player plays from: the local files and internet
// radio, then the music servers, the YouTube and SoundCloud sources and the podcasts of the
// user's accounts. It runs before the TUI takes the terminal, so the secrets file can ask for
// its passphrase there.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - sess: the session with the accounts and the secrets settings.
//   - ff: ffmpeg, which a Jellyfin server sends more formats as they are for, or nil.
//   - log: the logger for failures.
//
// Returns:
//   - *playerSources: the sources.
func registerSources(
	ctx context.Context, sess *session.Session, ff *ffmpeg.Decoder, log *zerolog.Logger,
) *playerSources {
	over := e2eenv.Read()
	servers := kinds(over.PlexTV, ff)
	registry, client := source.NewRegistry(), httpx.NewClient()

	registry.Register(source.LocalKey, source.Player{Open: &local.Source{}, Seek: nil, Warm: nil, Report: nil})
	registry.Register(source.RadioKey, source.Player{Open: radio.NewSource(client), Seek: nil, Warm: nil, Report: nil})

	onTerminal := secrets.Terminal(sess, sess.Dirs.SecretsFile(), os.Stdin, os.Stderr)
	conns, creds := accounts.NewConnector(servers).Start(ctx, sess.Store, onTerminal, registry, client, log)
	links := youtube.NewLinkHolder()
	videos := youtube.Register(ctx, sess.Store, registry, &youtube.RegisterOptions{
		Creds: creds, Find: ytdlp.FindRunner, HTTP: client, Links: links,
		Endpoints: youtube.Endpoints{Google: over.Google, LoopbackMedia: over.LoopbackMedia},
	}, log)
	tracks := soundcloud.Register(ctx, sess.Store, registry, creds, client, over.SoundCloud, log)
	pods, creds := podcast.Register(ctx, sess.Store, registry, &podcast.RegisterOptions{
		Creds: creds, OpenNow: onTerminal, OpenLater: secrets.Locked(sess, sess.Dirs.SecretsFile()), HTTP: client,
	}, log)

	return &playerSources{
		creds: creds, registry: registry, pods: pods, links: links,
		directory: browser.NewDefault(build.UserAgent(), over.RadioBrowser), picks: stations.NewPicks(),
		conns: roster.Connections{Servers: conns, YouTube: videos, SoundCloud: tracks, DB: sess.Store},
		kinds: servers, http: client,
	}
}
