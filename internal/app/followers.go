// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"sync"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/desktop/autostart"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/launcher"
	"github.com/nicholas-fedor/gofi/internal/desktop/mpris"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/desktop/tray"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/progress"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble/dispatch"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// follow starts what follows the controller, tracked by a wait group, until its context is
// canceled:
//   - the queue's saver.
//   - the clicks that tell radio-browser.info of the stations' starts.
//   - the scrobbler.
//   - the ReplayGain and equalizer watches.
//   - the articles names sort without, whose changes key the names again.
//   - the podcasts' refresher and progress.
//
// Parameters:
//   - ctx: cancellation for every follower.
//   - wg: tracks the followers.
//   - sess: the session with the settings and the store.
//   - ctrl: the controller they follow.
//   - srcs: the radio directory, the secrets store, and the podcasts.
//   - events: the bus that tells the TUI of the scrobbler's reports and of a change of the articles.
//   - log: receives their failures.
func follow(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, ctrl *playback.Controller, srcs *playerSources,
	events *changes.Bus, log *zerolog.Logger,
) {
	wg.Go(func() { resume.Follow(ctx, ctrl, sess.Store, log) })
	wg.Go(func() { stations.SendClicks(ctx, sess.Store, ctrl, srcs.directory, srcs.picks, sess.Settings, log) })
	wg.Go(dispatch.Start(ctx, ctrl, &dispatch.Deps{
		Store: sess.Store, Settings: sess.Settings, Secrets: srcs.secrets, HTTP: srcs.http, Players: srcs.registry,
		Log: log, Report: events.ScrobbleReport, Services: srcs.scrobbling,
	}, srcs.terminal))
	wg.Go(func() { replaygain.Watch(ctx, sess.Settings, ctrl, log) })
	wg.Go(func() { equalizer.Watch(ctx, sess.Settings, ctrl, log) })
	wg.Go(func() { srcs.articles.Run(ctx, events.ArticlesChanged) })
	wg.Go(func() { podcasts.RunRefresher(ctx, srcs.pods, sess.Settings, log) })
	wg.Go(func() { progress.Follow(ctx, ctrl, sess.Store, log) })
}

// followDesktop starts the desktop integrations, tracked by a wait group, until its context is
// canceled.
//
// They are the media controls, which the Plasma widget reads too, the notifications, and the start
// at login of gofi's systemd service. For gofi serve, they include the tray icon while desktop.tray
// is on. Under gofi serve, the desktop's controls raise and quit it. They share one session bus
// connection, which closes once they have all stopped.
//
// Parameters:
//   - ctx: cancellation for every integration.
//   - wg: tracks the integrations.
//   - sess: the session with the settings.
//   - ctrl: the controller they follow and drive.
//   - art: the art cache, whose covers the media controls show.
//   - names: names the sources.
//   - run: how the player runs, with what stops gofi serve and the terminal's notifications.
//   - log: receives their failures.
func followDesktop(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, ctrl *playback.Controller, art *covers.Cache,
	names accounts.Names, run *mode, log *zerolog.Logger,
) {
	var (
		app     mpris.App
		sharing sync.WaitGroup
	)

	shared := bus.NewSession(bus.Connect)
	user := systemd.NewUser(shared)

	sharing.Go(func() { autostart.Watch(ctx, sess.Settings, user, log) })

	if run.stop != nil {
		finder := terminal.NewFinder(terminal.SystemDirs())
		opener := launcher.New(sess.Settings, user, finder, launcher.Self(), run.stop)
		shown := settings.NewBoolGate(sess.Settings, settings.Tray)

		app = opener

		icon := tray.New(shared, ctrl, opener, log)

		sharing.Go(func() { followers.Supervise(ctx, ctrl, shown, icon, log) })
	}

	for _, each := range []followers.Follower{
		mpris.New(shared, ctrl, art, names.Registry, names, app, log),
		notify.New(shared, run.notices.Send, sess.Settings, log),
	} {
		sharing.Go(func() { followers.Supervise(ctx, ctrl, followers.AlwaysOn, each, log) })
	}

	wg.Go(func() {
		sharing.Wait()

		_ = shared.Close()
	})
}
