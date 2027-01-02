// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// playOptions configures a session of gofi debug play.
type playOptions struct {
	// Out receives status output.
	Out io.Writer
	// Settings supplies the output rate when SampleRate is zero.
	Settings *settings.Settings
	// Paths are the files to play, in order.
	Paths []string
	// SampleRate is the output rate. Zero means the audio.sample_rate setting, where auto follows
	// each track's rate.
	SampleRate int
}

var (
	// errNoFiles is returned when a debug play session is given no files.
	errNoFiles = errors.New("no files to play")
	// errNothingPlayable is returned when none of the files of a debug play session can be played.
	errNothingPlayable = errors.New("none of the files can be played")
)

// playFiles plays the files in opts until the queue ends, q is pressed, or ctx is canceled.
//
// Parameters:
//   - ctx: ends playback.
//   - opts: the files, the output rate, the settings, and where the status goes.
//
// Returns:
//   - error: the failure for no files, a file that cannot be read, or an output or terminal that
//     cannot open.
func playFiles(ctx context.Context, opts playOptions) error {
	if len(opts.Paths) == 0 {
		return errNoFiles
	}

	items, err := resolveItems(opts.Paths)
	if err != nil {
		return err
	}

	rate := opts.SampleRate
	if rate <= 0 {
		rate, err = opts.Settings.SampleRate(ctx)
		if err != nil {
			return fmt.Errorf("debug play: %w", err)
		}
	}

	// The device opens as the player's does, at the rate given, or following each track's rate for
	// auto where the sound server allows it. ffmpeg decodes the formats only it reads.
	eng, sink, err := engine.Open(ctx, engine.OpenOptions{AppName: build.Name, SampleRate: rate, Output: nil})
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	ff, err := ffmpeg.Find(ctx, eng.DecodeRate())
	if err != nil {
		ff = nil
	}

	registry := source.NewRegistry()
	registry.Register(source.LocalKey, source.Player{
		Open: &local.Source{}, Seek: nil, Warm: nil, Report: nil, Live: false, Revision: 0,
	})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ctrl := playback.New(sink, eng, open.New(registry, ff, nil), playback.Options{})

	var (
		wg     sync.WaitGroup
		runErr error
	)

	wg.Go(func() {
		runErr = ctrl.Run(ctx)
	})

	p := &player{out: opts.Out, ctrl: ctrl, state: playback.State{}, started: false}

	loopErr := p.loop(ctx, items)

	cancel()
	wg.Wait()

	return errors.Join(loopErr, runErr)
}

// resolveItems makes a playback item for each path, with the path made absolute.
//
// Parameters:
//   - paths: the files to play, in order.
//
// Returns:
//   - []queue.Item: one local item per path.
//   - error: a failure to make a path absolute.
func resolveItems(paths []string) ([]queue.Item, error) {
	items := make([]queue.Item, 0, len(paths))

	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", path, err)
		}

		items = append(items, queue.ItemOf(local.FileTrack(abs)))
	}

	return items, nil
}
