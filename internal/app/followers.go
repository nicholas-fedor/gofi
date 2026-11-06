// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"sync"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/desktop/autostart"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/launcher"
	"github.com/nicholas-fedor/gofi/internal/desktop/mpris"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/desktop/tray"
	"github.com/nicholas-fedor/gofi/internal/desktop/widget"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// follow starts what follows the controller on wg until ctx is canceled:
//   - the queue's saver.
//   - the clicks that tell radio-browser.info of the stations' starts.
//   - the notifications.
//   - the start at login of gofi's systemd service.
//   - the scrobbler.
//   - the ReplayGain watch.
//   - the podcasts' refresher and progress.
//
// Parameters:
//   - ctx: cancellation for every follower.
//   - wg: tracks the followers.
//   - sess: the session with the settings and the store.
//   - ctrl: the controller they follow.
//   - srcs: the radio directory, the secrets store and the podcasts.
//   - feed: carries the scrobbler's reports to the TUI.
//   - log: receives their failures.
func follow(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, ctrl *playback.Controller, srcs *playerSources,
	feed *scrobble.Feed, log *zerolog.Logger,
) {
	over := e2eenv.Read()
	ends := scrobble.DefaultEndpoints().With(over.ListenBrainz, over.Lastfm)

	wg.Go(func() { resume.Follow(ctx, ctrl, sess.Store, log) })
	wg.Go(func() { stations.SendClicks(ctx, sess.Store, ctrl, srcs.directory, srcs.picks, sess.Settings, log) })
	wg.Go(func() { followers.Supervise(ctx, ctrl, followers.AlwaysOn, notify.New(sess.Settings, log), log) })
	wg.Go(func() { autostart.Watch(ctx, sess.Settings, systemd.User{}, log) })
	wg.Go(scrobble.Start(ctx, ctrl, sess, srcs.creds, srcs.registry, ends, feed, log))
	wg.Go(func() { replaygain.Watch(ctx, sess.Settings, ctrl, log) })
	wg.Go(func() { podcasts.RunRefresher(ctx, srcs.pods, sess.Settings, log) })
	wg.Go(func() { podcasts.FollowProgress(ctx, ctrl, sess.Store, log) })
}

// followDesktop starts the desktop integrations on wg until ctx is canceled. They are the media
// controls and the Plasma widget's object. For gofi serve, they include the tray icon while
// desktop.tray is on. Under gofi serve, the desktop's controls raise and quit it. The media
// controls share one session bus connection, which closes once they have stopped.
//
// Parameters:
//   - ctx: cancellation for every integration.
//   - wg: tracks the integrations.
//   - sess: the session with the settings.
//   - ctrl: the controller they follow and drive.
//   - art: the art cache, whose covers the media controls and the widget show.
//   - stop: stops gofi serve, or nil when gofi runs its own TUI.
//   - log: receives their failures.
func followDesktop(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, ctrl *playback.Controller, art *covers.Cache,
	stop func(), log *zerolog.Logger,
) {
	var (
		app     mpris.App
		sharing sync.WaitGroup
	)

	shared := bus.NewSession(bus.Connect)

	if stop != nil {
		finder := terminal.NewFinder(terminal.SystemDirs())
		opener := launcher.New(sess.Settings, systemd.User{}, finder, launcher.Self(), stop)
		shown := settings.NewBoolGate(sess.Settings, settings.Tray)

		app = opener

		wg.Go(func() { followers.Supervise(ctx, ctrl, shown, tray.New(ctrl, opener, log), log) })
	}

	controls := mpris.New(shared, ctrl, art.Path, app, log)

	sharing.Go(func() { followers.Supervise(ctx, ctrl, followers.AlwaysOn, controls, log) })
	wg.Go(func() {
		sharing.Wait()

		_ = shared.Close()
	})
	wg.Go(func() { followers.Supervise(ctx, ctrl, followers.AlwaysOn, widget.New(ctrl, art.Path, app, log), log) })
}
