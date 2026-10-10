// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/resume"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// RunOptions configures [Run].
type RunOptions struct {
	// DataDir replaces the data directory when not empty.
	DataDir string
	// LogLevel is the lowest level written to the log file.
	LogLevel string
}

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// Run owns a data directory and runs the TUI until the user quits or ctx is canceled. The saved
// queue is restored paused, and saved again on the way out.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - opts: the data directory override and the log level.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func Run(ctx context.Context, opts RunOptions) error {
	sess, err := session.Open(ctx, opts.DataDir)
	if err != nil {
		return fmt.Errorf("start player: %w", err)
	}

	log, logFile, err := logging.Open(filepath.Join(sess.Dirs.State, "gofi.log"), opts.LogLevel)
	if err != nil {
		return errors.Join(err, sess.Close())
	}

	log.Info().Str("data", sess.Dirs.Data).Msg("starting")

	err = runPlayer(log.WithContext(ctx), sess, &log)
	if err != nil {
		log.Error().Err(err).Msg("stopped")
	}

	return errors.Join(err, logFile.Close(), sess.Close())
}

// runPlayer opens the audio device and runs the controller, the saver and the TUI together.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - sess: the open session with the settings and the store.
//   - log: the logger for background failures.
//
// Returns:
//   - error: the failure that stopped the player, or nil when the user quit.
func runPlayer(ctx context.Context, sess *session.Session, log *zerolog.Logger) error {
	registry := sources.NewRegistry()
	titles := radio.NewTitles()

	registry.Register(local.Name, &local.Source{})
	registry.Register(radio.Name, radio.NewSource(httpx.NewClient(), titles))

	conns := registerRemote(ctx, sess, registry, log)

	ctrl, err := newController(ctx, sess, registry)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	// Cancel before waiting, so every goroutine below sees the shutdown.
	defer wg.Wait()
	defer cancel()

	wg.Go(func() {
		runErr := ctrl.Run(ctx)
		if runErr != nil {
			log.Error().Err(runErr).Msg("controller stopped")
		}
	})

	err = restore(ctx, ctrl, sess)
	if err != nil {
		log.Warn().Err(err).Msg("could not restore the saved queue")
	}

	wg.Go(func() {
		saveErr := resume.Run(ctx, ctrl, sess.Store, resume.DefaultInterval)
		if saveErr != nil {
			log.Error().Err(saveErr).Msg("could not save the queue")
		}
	})

	wg.Go(func() { serveRemote(ctx, ctrl, sess, log) })
	wg.Go(func() { forwardTitles(ctx, titles, ctrl) })

	model, err := modelFromSettings(ctx, ctrl, sess,
		connectSources(sess.Store, conns, localInSearch(ctx, sess.Settings, log)), log)
	if err != nil {
		return err
	}

	program := tea.NewProgram(model, tea.WithContext(ctx))

	wg.Go(func() { bridge(ctx, ctrl, program) })

	_, err = program.Run()

	return runError(err)
}

// runError turns the program's exit error into the run's result. A killed program is the normal
// quit path, unless bubbletea killed it after recovering from a panic, which fails the run.
//
// Parameters:
//   - err: the error [tea.Program.Run] returned, or nil.
//
// Returns:
//   - error: nil for a clean quit, or the wrapped failure.
func runError(err error) error {
	if err == nil || (errors.Is(err, tea.ErrProgramKilled) && !errors.Is(err, tea.ErrProgramPanic)) {
		return nil
	}

	return fmt.Errorf("run tui: %w", err)
}

// newController opens the audio device at the configured sample rate and builds the playback
// controller on it, playing from registry.
//
// Parameters:
//   - ctx: cancellation for the settings read and the device open.
//   - sess: the session with the settings.
//
// Returns:
//   - *playback.Controller: the controller, not yet running.
//   - error: the settings or audio device failure.
func newController(
	ctx context.Context, sess *session.Session, registry *sources.Registry,
) (*playback.Controller, error) {
	rate, err := sess.Settings.Int(ctx, "audio.sample_rate")
	if err != nil {
		return nil, fmt.Errorf("read sample rate: %w", err)
	}

	engine := audio.NewEngine(rate)

	// ffmpeg decodes straight to the output rate, so nothing needs resampling after it. Without
	// it, the formats only ffmpeg reads fail to open, and gofi doctor says why.
	ff, err := audio.FindFFmpeg(rate)
	if err == nil {
		registry.UseFFmpeg(ff)
	}

	sink, err := audio.Open(ctx, audio.Options{
		AppName:      appName,
		SampleRate:   rate,
		DeviceBuffer: 0,
		StreamBuffer: streamBuffer,
	}, engine)
	if err != nil {
		return nil, fmt.Errorf("%w (run gofi doctor)", err)
	}

	return playback.New(sink, engine, registry, playback.Options{}), nil
}

// registerRemote registers the playback source of every server the user added. It runs before
// the TUI takes the screen, so the secrets file can ask for its passphrase on the terminal.
// Playback carries on with local files when the secrets store or a server is unavailable.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - sess: the session with the sources and the secrets settings.
//   - registry: receives the sources.
//   - log: the logger for failures.
//
// Returns:
//   - []remote.Connection: one connection for each account. When the secrets store or the
//     servers cannot be opened, each account still comes back, with the reason as its error.
//     It is nil when the accounts cannot be listed.
func registerRemote(
	ctx context.Context, sess *session.Session, registry *sources.Registry, log *zerolog.Logger,
) []remote.Connection {
	all, err := accounts.List(ctx, sess.Store)
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return nil
	}

	if len(all) == 0 {
		return nil
	}

	creds, err := sess.Secrets(ctx, secrets.TerminalAsker(os.Stdin, os.Stderr))
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return unreachable(all, err)
	}

	conns, err := remote.Register(ctx, sess.Store, creds, registry, httpx.NewClient())
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return unreachable(all, err)
	}

	errs := make([]error, 0, len(conns))
	for i := range conns {
		errs = append(errs, conns[i].Err)
	}

	err = errors.Join(errs...)
	if err != nil {
		log.Warn().Err(err).Msg("some music servers are off")
	}

	return conns
}

// unreachable returns a connection for each account that carries err in place of a server.
//
// Parameters:
//   - all: the accounts.
//   - err: why no server could be built.
//
// Returns:
//   - []remote.Connection: the connections, in the order of all.
func unreachable(all []accounts.Account, err error) []remote.Connection {
	conns := make([]remote.Connection, 0, len(all))
	for i := range all {
		conns = append(conns, remote.Connection{Server: nil, Err: err, Acct: all[i]})
	}

	return conns
}

// restore loads the saved queue into the controller.
//
// Parameters:
//   - ctx: cancellation for the load and the restore.
//   - ctrl: the controller to restore into.
//   - sess: the session whose store holds the saved queue.
//
// Returns:
//   - error: the load or restore failure.
func restore(ctx context.Context, ctrl *playback.Controller, sess *session.Session) error {
	saved, err := resume.Load(ctx, sess.Store)
	if err != nil {
		return fmt.Errorf("load queue: %w", err)
	}

	err = ctrl.Restore(ctx, &saved)
	if err != nil {
		return fmt.Errorf("restore queue: %w", err)
	}

	return nil
}

// modelFromSettings builds the root model from the settings.
//
// Parameters:
//   - ctx: cancellation for the settings reads, the model's controller calls and its requests
//     to the sources.
//   - ctrl: the controller the model drives.
//   - sess: the session with the settings.
//   - lineup: the sources the model browses, in display order.
//   - log: the logger the model writes to.
//
// Returns:
//   - *Model: the root model.
//   - error: the theme or settings failure.
func modelFromSettings(
	ctx context.Context, ctrl *playback.Controller, sess *session.Session, lineup []Source, log *zerolog.Logger,
) (*Model, error) {
	// Themes come from the built-in set, and the settings pick one of them.
	themes, err := theme.Builtin()
	if err != nil {
		return nil, fmt.Errorf("load themes: %w", err)
	}

	name, err := sess.Settings.Get(ctx, "ui.theme")
	if err != nil {
		return nil, fmt.Errorf("read theme: %w", err)
	}

	appearance, err := sess.Settings.Get(ctx, "ui.appearance")
	if err != nil {
		return nil, fmt.Errorf("read appearance: %w", err)
	}

	return NewModel(ctx, ctrl, &Options{
		Sources:    lineup,
		Themes:     themes,
		Theme:      name.Text,
		Appearance: appearance.Text,
		Log:        *log,
	}), nil
}

// serveRemote answers gofi commands on the session's socket until ctx is canceled. Playback
// carries on without remote control when the socket cannot be bound.
//
// Parameters:
//   - ctx: cancellation for the server.
//   - ctrl: the controller the commands drive.
//   - sess: the session whose directories name the socket and whose store resolves paths.
//   - log: the logger for server failures.
func serveRemote(ctx context.Context, ctrl *playback.Controller, sess *session.Session, log *zerolog.Logger) {
	ln, err := ipc.Listen(ctx, sess.Dirs.Socket())
	if err != nil {
		log.Warn().Err(err).Msg("remote control is off")

		return
	}

	err = ipc.NewServer(ctrl, storeLibrary{db: sess.Store}, log).Serve(ctx, ln)
	if err != nil {
		log.Error().Err(err).Msg("remote control stopped")
	}
}

// forwardTitles hands what radio stations say is on air to the controller until ctx ends.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - titles: the title box the radio source fills.
//   - ctrl: the controller that shows the titles.
func forwardTitles(ctx context.Context, titles *radio.Titles, ctrl *playback.Controller) {
	for {
		ref, title, ok := titles.Next(ctx)
		if !ok {
			return
		}

		// A controller that takes no more commands has stopped, and the run is ending.
		err := ctrl.SetStreamTitle(ctx, radio.Name, ref, title)
		if err != nil {
			return
		}
	}
}

// bridge forwards the latest playback state to the program until ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the subscription.
//   - ctrl: the controller whose state is forwarded.
//   - program: the program that receives the state.
func bridge(ctx context.Context, ctrl *playback.Controller, program *tea.Program) {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return
	}

	for st := range states {
		program.Send(stateMsg(st))
	}
}
