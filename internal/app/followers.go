// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"sync"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/autostart"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// follow starts what follows the controller on wg until ctx is canceled: the queue's saver, the
// stations' titles, the fill of their details and the clicks that tell radio-browser.info of
// their starts, the notifications, the start at login of gofi's systemd
// service, the scrobbler, the ReplayGain watch, and the podcasts' refresher and progress.
//
// Parameters:
//   - ctx: cancellation for every follower.
//   - wg: tracks the followers.
//   - sess: the session with the settings and the store.
//   - ctrl: the controller they follow.
//   - srcs: the radio's reports and directory, the secrets store, the connector and the
//     podcasts.
//   - feed: carries the scrobbler's reports to the TUI.
//   - log: receives their failures.
func follow(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, ctrl *playback.Controller, srcs *playerSources,
	feed *scrobble.Feed, log *zerolog.Logger,
) {
	over := e2eenv.Read()
	ends := scrobble.DefaultEndpoints().With(over.ListenBrainz, over.Lastfm)

	wg.Go(func() { resume.Follow(ctx, ctrl, sess.Store, log) })
	wg.Go(func() { srcs.titles.Forward(ctx, ctrl) })
	wg.Go(func() { stations.ForwardStreams(ctx, sess.Store, srcs.streams, ctrl, log) })
	wg.Go(func() { stations.SendClicks(ctx, sess.Store, ctrl, srcs.directory, srcs.picks, sess.Settings, log) })
	wg.Go(func() { followers.Supervise(ctx, ctrl, notify.New(sess.Settings, log), log) })
	wg.Go(func() { autostart.Watch(ctx, sess.Settings, systemd.User{}, log) })
	wg.Go(scrobble.Start(ctx, ctrl, sess, srcs.creds, srcs.connector, ends, feed, log))
	wg.Go(func() { replaygain.Watch(ctx, sess.Settings, ctrl, log) })
	wg.Go(func() { podcasts.RunRefresher(ctx, srcs.pods, sess.Settings, log) })
	wg.Go(func() { podcasts.FollowProgress(ctx, ctrl, sess.Store, log) })
}
