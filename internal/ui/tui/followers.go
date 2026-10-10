// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"sync"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	"github.com/nicholas-fedor/gofi/internal/art"
	"github.com/nicholas-fedor/gofi/internal/mpris"
	"github.com/nicholas-fedor/gofi/internal/notify"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/replaygain"
	"github.com/nicholas-fedor/gofi/internal/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/podcast"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// playerFollowers are what the goroutines that follow the player work with.
type playerFollowers struct {
	// sess is the open session with the settings and the store.
	sess *session.Session
	// ctrl is the controller they follow.
	ctrl *playback.Controller
	// titles carries the stations' titles to the controller.
	titles *radio.Titles
	// covers is the art cache, whose covers the media controls show.
	covers *art.Cache
	// creds is the secrets store the scrobbler reads its links from, or nil.
	creds secrets.Store
	// feed carries the scrobbler's reports to the TUI.
	feed *scrobble.Feed
	// pods are the podcasts, whose feeds refresh and whose episodes' progress is kept.
	pods *podcasts.Library
	// log receives their failures.
	log *zerolog.Logger
}

// follow starts the goroutines that follow the player on wg until ctx is canceled: the queue's
// saver, the stations' titles, the media controls and notifications, the scrobbler, the
// ReplayGain watch and the podcasts' refresher and progress.
//
// Parameters:
//   - ctx: cancellation for every goroutine.
//   - wg: tracks the goroutines.
func (f *playerFollowers) follow(ctx context.Context, wg *sync.WaitGroup) {
	wg.Go(func() { saveQueue(ctx, f.ctrl, f.sess, f.log) })
	wg.Go(func() { forwardTitles(ctx, f.titles, f.ctrl) })
	wg.Go(func() { desktopStopped(f.log, "media controls", mpris.Run(ctx, f.ctrl, f.covers.Path, f.log)) })
	wg.Go(func() { desktopStopped(f.log, "notifications", notify.Run(ctx, f.ctrl, f.sess.Settings, f.log)) })
	wg.Go(scrobble.Start(ctx, f.ctrl, f.sess, f.creds, f.feed, f.log))
	wg.Go(func() { replaygain.Watch(ctx, f.sess.Settings, f.ctrl, f.log) })
	followPodcasts(ctx, wg, f.pods, f.ctrl, f.sess, f.log)
}

// registerPodcasts registers the podcast source, which plays the episodes of the podcasts in the
// session's database, and returns the podcasts, whose feeds the refresher and the socket's
// commands fetch.
//
// Parameters:
//   - sess: the session with the database.
//   - registry: the registry the controller opens items through.
//
// Returns:
//   - *podcasts.Library: the podcasts.
func registerPodcasts(sess *session.Session, registry *sources.Registry) *podcasts.Library {
	client := httpx.NewClient()

	registry.Register(podcast.Name, podcast.NewSource(sess.Store, client))

	return podcasts.NewLibrary(sess.Store, client)
}

// followPodcasts starts the refresher of the podcasts' feeds and the follower of the episodes'
// progress, which end with ctx.
//
// Parameters:
//   - ctx: the lifetime of both.
//   - wg: tracks their goroutines.
//   - pods: the podcasts.
//   - ctrl: the controller whose episodes the follower follows.
//   - sess: the session with the settings and the database.
//   - log: receives their failures.
func followPodcasts(
	ctx context.Context, wg *sync.WaitGroup, pods *podcasts.Library, ctrl *playback.Controller,
	sess *session.Session, log *zerolog.Logger,
) {
	wg.Go(func() { podcasts.RunRefresher(ctx, pods, sess.Settings, log) })
	wg.Go(func() { podcasts.FollowProgress(ctx, ctrl, sess.Store, log) })
}

// saveQueue saves the queue as it changes until ctx is canceled, and once more then.
//
// Parameters:
//   - ctx: cancellation for the saver.
//   - ctrl: the controller whose queue is saved.
//   - sess: the session whose store holds the saved queue.
//   - log: the logger for save failures.
func saveQueue(ctx context.Context, ctrl *playback.Controller, sess *session.Session, log *zerolog.Logger) {
	err := resume.Run(ctx, ctrl, sess.Store, resume.DefaultInterval)
	if err != nil {
		log.Error().Err(err).Msg("could not save the queue")
	}
}

// followStations runs what follows the stations on wg until ctx is canceled: the fill of each
// station's unknown details from what its stream reports as it opens, and the clicks that tell
// radio-browser.info of each start of a station picked from it, added or played from Browse. The
// client names gofi and its version as the CLI's does, and finds the directory's servers at its
// first request: the first such start, or the first query of Browse once it opens, so a run that
// does neither never reaches the directory.
//
// Parameters:
//   - ctx: cancellation for both.
//   - wg: tracks the goroutines.
//   - sess: the session whose store holds the stations.
//   - streams: the report box the radio source fills.
//   - ctrl: the controller that takes the reports and whose plays count.
//   - log: the logger for fills and clicks that fail.
//
// Returns:
//   - radioLinks: the client and the picks, which Browse shares.
func followStations(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, streams *radio.Streams,
	ctrl *playback.Controller, log *zerolog.Logger,
) radioLinks {
	links := radioLinks{directory: browser.NewDefault(metadata.GetInfo().Version), picks: stations.NewPicks()}

	wg.Go(func() { stations.ForwardStreams(ctx, sess.Store, streams, ctrl, log) })
	wg.Go(func() { stations.SendClicks(ctx, sess.Store, ctrl, links.directory, links.picks, log) })

	return links
}

// desktopStopped logs why a desktop integration stopped, if it failed. A session without a bus
// is logged at Info, because gofi runs on without the integration.
//
// Parameters:
//   - log: the logger.
//   - integration: names the integration, such as media controls.
//   - err: what the integration's Run returned.
func desktopStopped(log *zerolog.Logger, integration string, err error) {
	if err == nil {
		return
	}

	if errors.Is(err, sessionbus.ErrUnreachable) {
		log.Info().Err(err).Str("integration", integration).Msg("desktop integration is off")

		return
	}

	log.Warn().Err(err).Str("integration", integration).Msg("desktop integration stopped")
}
