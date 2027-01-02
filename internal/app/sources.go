// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/accounts/mirror"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sortkeys"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan/scanner"
	"github.com/nicholas-fedor/gofi/internal/source/podcast"
	"github.com/nicholas-fedor/gofi/internal/source/radio"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// playerSources are what the player plays from and what the radio source reports, registered before
// the TUI takes the terminal.
type playerSources struct {
	// secrets holds the secrets store of the running gofi, which the sources, the keepers, and the
	// scrobbler share. Startup opened it, or a flow opens it later.
	secrets *secrets.Holder
	// terminal opens the secrets store, asking on the terminal gofi started on.
	terminal secrets.Opener
	// registry opens the queue's items from every source.
	registry *source.Registry
	// pods are the podcasts.
	pods *podcasts.Library
	// episodes plays the podcasts' episodes and fetches their images.
	episodes *podcast.Source
	// radio plays the internet radio stations and fetches the art they name.
	radio *radio.Source
	// directory is the radio-browser.info client, which finds its servers at its first request.
	directory *directory.Client
	// picks are the stations played from Browse without being added.
	picks *stations.Picks
	// ytdlp runs yt-dlp for the YouTube sources, and remembers whether it works.
	ytdlp *ytdlp.Runner
	// kinds sign in to the music servers and build them, by kind.
	kinds map[string]accounts.Kind
	// copies keeps the copies of the music servers' listings, which their sources list from.
	copies *mirror.Keeper
	// articles holds the articles names sort without, which the index and the copies key by.
	articles *sortkeys.Articles
	// http is the HTTP client the sources and the keepers share, with its connections.
	http *http.Client
	// scrobbling are the scrobbling services, which the scrobbler sends to and the keepers link.
	scrobbling scrobble.Services
}

// registerSources registers every source the player plays from.
//
// First come the local files and internet radio. Then come the music servers, the YouTube and
// SoundCloud sources, and the podcasts of the user's accounts. It runs before the TUI takes the
// terminal, while the secrets file can still ask for its passphrase there.
//
// Parameters:
//   - ctx: bounds the queries, the credential reads, and the prompt.
//   - sess: the session with the accounts and the secrets settings.
//   - log: the logger for the failure of a source, which leaves the others playing.
//
// Returns:
//   - *playerSources: the sources.
//   - error: ctx's end, such as on ctrl+c at the prompt.
func registerSources(ctx context.Context, sess *session.Session, log *zerolog.Logger) (*playerSources, error) {
	over := e2eenv.Read()
	mirrored := mirror.New(sess.Store)
	articles := sortkeys.New(sess.Settings, log, scanner.New(sess.Store), mirrored)

	//nolint:errcheck // A failed read keeps the default articles until the follower reads the setting.
	_ = articles.Load(ctx)

	mirrored.UseArticles(articles.Current)

	runner := ytdlp.Installed()
	servers := kinds(&over, runner, ffmpeg.Installed(), articles.Current)
	registry, client := source.NewRegistry(), httpx.NewClient()
	radioSource := radio.NewSource(client)

	local := new(index.NewConnection(sess.Store))
	library.CountPlays(local, history.NewLog(sess.Store), articles.Current)
	registry.Put(local)
	registry.Register(source.RadioKey, source.Player{
		Open: radioSource, Seek: nil, Warm: nil, Report: nil, Live: true, Revision: 0,
	})

	path := sess.Dirs.SecretsFile()
	onTerminal, later := secrets.Terminal(sess, path, os.Stdin, os.Stderr), secrets.Locked(sess, path)
	copies := mirror.NewKeeper(mirrored, log)
	creds := manager.NewConnector(servers).Mirrored(copies).Start(ctx, sess.Store, onTerminal, registry, client, log)

	if ctx.Err() != nil {
		return nil, fmt.Errorf("register the music servers: %w", context.Cause(ctx))
	}

	pods, creds := podcasts.Start(ctx, sess.Store, &podcasts.StartOptions{
		Creds: creds, OpenNow: onTerminal, OpenLater: later, HTTP: client,
	}, log)

	if ctx.Err() != nil {
		return nil, fmt.Errorf("register the podcasts: %w", context.Cause(ctx))
	}

	episodes := podcast.NewSource(sess.Store, client, pods)
	registry.Register(source.PodcastKey, source.Player{
		Open: episodes, Seek: episodes, Warm: nil, Report: nil, Live: false, Revision: 0,
	})

	return &playerSources{
		secrets: secrets.NewHolder(creds, later, secrets.KeepInFile(sess, path)), terminal: onTerminal,
		registry: registry, pods: pods, episodes: episodes, radio: radioSource,
		directory: directory.NewDefault(over.RadioBrowser), picks: stations.NewPicks(),
		ytdlp: runner, kinds: servers, copies: copies, articles: articles, http: client,
		scrobbling: scrobbleServices(&over),
	}, nil
}

// scrobbleServices returns the services gofi scrobbles to, which are ListenBrainz and Last.fm in
// that order. Each is on its own API root unless the end-to-end tests give the root of a fake.
//
// Parameters:
//   - over: the end-to-end tests' addresses of ListenBrainz and Last.fm, or none.
//
// Returns:
//   - scrobble.Services: the services.
func scrobbleServices(over *e2eenv.Overrides) scrobble.Services {
	return scrobble.Services{
		listenbrainz.NewService(cmp.Or(over.ListenBrainz, listenbrainz.DefaultURL)),
		lastfm.NewService(cmp.Or(over.Lastfm, lastfm.DefaultURL)),
	}
}
