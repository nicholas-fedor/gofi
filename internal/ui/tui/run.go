// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// RunOptions configures [Run].
type RunOptions struct {
	// DataDir replaces the data directory when not empty.
	DataDir string
	// LogLevel is the lowest level written to the log file.
	LogLevel string
}

// Run owns a data directory and runs the TUI until the user quits or ctx is canceled. The saved
// queue is restored paused, and saved again on the way out.
func Run(ctx context.Context, opts RunOptions) error {
	sess, err := session.Open(ctx, opts.DataDir)
	if err != nil {
		return err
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
func runPlayer(ctx context.Context, sess *session.Session, log *zerolog.Logger) error {
	rate, err := sess.Settings.Int(ctx, "audio.sample_rate")
	if err != nil {
		return err
	}

	engine := audio.NewEngine(rate)

	sink, err := audio.Open(ctx, audio.Options{
		AppName:      appName,
		SampleRate:   rate,
		StreamBuffer: streamBuffer,
	}, engine)
	if err != nil {
		return fmt.Errorf("%w (run gofi doctor)", err)
	}

	registry := sources.NewRegistry()
	registry.Register(local.Name, &local.Source{})

	ctrl := playback.New(sink, engine, registry, playback.Options{})

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	// Cancel before waiting, so every goroutine below sees the shutdown.
	defer wg.Wait()
	defer cancel()

	wg.Go(func() { _ = ctrl.Run(ctx) }) // Run only returns nil.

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

	model, err := newModel(ctx, ctrl, sess, log)
	if err != nil {
		return err
	}

	program := tea.NewProgram(model, tea.WithContext(ctx))

	wg.Go(func() { bridge(ctx, ctrl, program) })

	_, err = program.Run()
	if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return fmt.Errorf("run tui: %w", err)
	}

	return nil
}

// restore loads the saved queue into the controller.
func restore(ctx context.Context, ctrl *playback.Controller, sess *session.Session) error {
	saved, err := resume.Load(ctx, sess.Store)
	if err != nil {
		return err
	}

	return ctrl.Restore(ctx, &saved)
}

// newModel builds the root model from the settings.
func newModel(
	ctx context.Context, ctrl *playback.Controller, sess *session.Session, log *zerolog.Logger,
) (*Model, error) {
	themes, err := theme.Builtin()
	if err != nil {
		return nil, err
	}

	name, err := sess.Settings.Get(ctx, "ui.theme")
	if err != nil {
		return nil, err
	}

	appearance, err := sess.Settings.Get(ctx, "ui.appearance")
	if err != nil {
		return nil, err
	}

	return NewModel(ctx, ctrl, &Options{
		Themes:     themes,
		Theme:      name.Text,
		Appearance: appearance.Text,
		Log:        *log,
	}), nil
}

// bridge forwards the latest playback state to the program until ctx is canceled.
func bridge(ctx context.Context, ctrl *playback.Controller, program *tea.Program) {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return
	}

	for st := range states {
		program.Send(stateMsg(st))
	}
}
