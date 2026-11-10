// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/format"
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

// player is one debug play session.
type player struct {
	// out receives status output.
	out io.Writer
	// ctrl is the playback controller.
	ctrl *playback.Controller
	// state is the last state shown.
	state playback.State
	// started is whether an item has been heard playing.
	started bool
}

const (
	// seekStep is how far the arrow keys seek.
	seekStep = 5 * time.Second
	// volumeStep is how much the volume keys change the volume.
	volumeStep = 0.1
	// keyHelp lists the controls.
	keyHelp = "space pause  n next  b back  ←/→ seek  ↑/↓ volume  r repeat  s shuffle  q quit"
)

var (
	// errNoFiles is returned when a debug play session is given no files.
	errNoFiles = errors.New("no files to play")
	// errNothingPlayable is returned when none of the files of a debug play session can be played.
	errNothingPlayable = errors.New("none of the files can be played")
)

// playFiles plays the files in opts until the queue ends or q is pressed. Canceling ctx stops it
// too.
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

	// The device opens as the player's does: at the rate given, or following each track's rate
	// for auto where the sound server allows it. ffmpeg decodes the formats only it reads.
	eng, sink, err := engine.Open(ctx, engine.OpenOptions{AppName: build.Name, SampleRate: rate, Null: false})
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	ff, err := ffmpeg.Find(ctx, eng.DecodeRate())
	if err != nil {
		ff = nil
	}

	registry := source.NewRegistry()
	registry.Register(source.LocalKey, source.Player{
		Open: &local.Source{}, Seek: nil, Warm: nil, Report: nil, Live: false,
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

// applySetting applies a volume, repeat, or shuffle control. Other controls do nothing.
func (p *player) applySetting(ctx context.Context, pressed key) error {
	var err error

	switch pressed {
	case keyVolumeUp:
		err = p.ctrl.SetVolume(ctx, playback.VolumeTarget(p.state.Volume, volumeStep))
	case keyVolumeDown:
		err = p.ctrl.SetVolume(ctx, playback.VolumeTarget(p.state.Volume, -volumeStep))
	case keyRepeat:
		err = p.ctrl.SetRepeat(ctx, playback.NextRepeat(p.state.Repeat))
	case keyShuffle:
		err = p.ctrl.SetShuffle(ctx, !p.state.Shuffle)
	default:
	}

	if err != nil {
		return fmt.Errorf("apply setting: %w", err)
	}

	return nil
}

// applyTransport applies a transport control. Any other control is applied as a volume, repeat or
// shuffle setting.
func (p *player) applyTransport(ctx context.Context, pressed key) error {
	var err error

	switch pressed {
	case keyToggle:
		err = p.ctrl.Toggle(ctx)
	case keyNext:
		err = p.ctrl.Next(ctx)
	case keyPrev:
		err = p.ctrl.Prev(ctx)
	case keySeekBack:
		err = p.ctrl.Seek(ctx, playback.SeekTarget(p.state.Position, -seekStep))
	case keySeekForward:
		err = p.ctrl.Seek(ctx, playback.SeekTarget(p.state.Position, seekStep))
	default:
		return p.applySetting(ctx, pressed)
	}

	if err != nil {
		return fmt.Errorf("apply control: %w", err)
	}

	return nil
}

// handle applies one control and prints any error.
func (p *player) handle(ctx context.Context, pressed key) {
	err := p.applyTransport(ctx, pressed)
	if err != nil {
		p.linef("error: %v", err)
	}
}

// linef prints a full line above the status line, its text from tags and errors made safe to
// show.
func (p *player) linef(layout string, args ...any) {
	_, _ = fmt.Fprint(p.out, "\r\x1b[2K"+format.Printable(fmt.Sprintf(layout, args...), "")+"\r\n")
}

// loop plays items and handles state changes and keys until playback ends.
func (p *player) loop(ctx context.Context, items []queue.Item) error {
	states, err := p.ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	keys := make(chan key)

	restore := p.startKeys(ctx, keys)
	defer restore()

	err = p.start(ctx, items)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case state, ok := <-states:
			if !ok {
				return nil
			}

			done, stateErr := p.onState(&state)
			if done {
				return stateErr
			}
		case pressed := <-keys:
			if p.onKey(ctx, pressed) {
				return nil
			}
		}
	}
}

// onKey handles one pressed control and reports whether it ends playback.
func (p *player) onKey(ctx context.Context, pressed key) bool {
	if pressed == keyQuit {
		p.linef("")

		return true
	}

	p.handle(ctx, pressed)

	return false
}

// onState shows a new state and reports whether playback has ended: at the end of the queue, or
// with nothing heard once the items tried failed to open.
//
// Parameters:
//   - state: the new state.
//
// Returns:
//   - bool: whether playback has ended.
//   - error: a failure saying none of the files can be played when nothing opened.
func (p *player) onState(state *playback.State) (bool, error) {
	p.show(state)

	p.started = p.started || state.Heard()

	if state.Loading || state.Status != playback.StatusStopped {
		return false, nil
	}

	switch {
	case p.started && state.Current == 0:
		p.linef("")

		return true, nil
	case !p.started && state.Err != nil:
		p.linef("")

		return true, errNothingPlayable
	default:
		return false, nil
	}
}

// show prints track changes and errors on their own lines and keeps a live status line.
func (p *player) show(state *playback.State) {
	prev := p.state

	p.state = *state

	if state.Current != prev.Current && state.Current != 0 {
		if idx := state.Index(); idx >= 0 {
			p.linef("%d/%d  %s", idx+1, len(state.Queue), state.Queue[idx].Item.Title)
		}
	}

	if state.Err != nil && !errors.Is(state.Err, prev.Err) {
		p.linef("error: %v", state.Err)
	}

	// Carriage returns keep the status on one line, and raw mode needs \r before \n.
	_, _ = fmt.Fprint(p.out, "\r\x1b[2K"+format.Printable(statusLine(state), ""))
}

// start plays the queue from its first item. The controller goes on to the items after one that
// does not open, and the state reports each that does not.
func (p *player) start(ctx context.Context, items []queue.Item) error {
	err := p.ctrl.Play(ctx, items, 0)
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	return nil
}

// startKeys puts the terminal in raw mode and starts reading controls from it. It returns a
// function that restores the terminal. Without a usable terminal, playback runs without keys.
func (p *player) startKeys(ctx context.Context, keys chan<- key) func() {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return func() {}
	}

	// Read deadlines let the key reader stop on cancellation.
	if tty.SetReadDeadline(time.Time{}) != nil {
		_ = tty.Close()

		return func() {}
	}

	saved, err := withFD(tty, term.MakeRaw)
	if err != nil {
		_ = tty.Close()

		return func() {}
	}

	readerCtx, stopReader := context.WithCancel(ctx)

	var readers sync.WaitGroup

	readers.Go(func() {
		//nolint:errcheck // A failed tty only disables the keys.
		_ = readKeys(readerCtx, tty, keys)
	})

	p.linef("%s", keyHelp)

	return func() {
		stopReader()
		readers.Wait()

		//nolint:errcheck // Restoring the terminal is best effort while playback ends.
		_, _ = withFD(tty, func(fd int) (*term.State, error) {
			return nil, term.Restore(fd, saved)
		})
		_ = tty.Close()
	}
}

// withFD runs apply with the descriptor of f. Unlike File.Fd, it leaves the descriptor in
// non-blocking mode, which read deadlines depend on.
func withFD(f *os.File, apply func(fd int) (*term.State, error)) (*term.State, error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return nil, fmt.Errorf("terminal: %w", err)
	}

	var (
		state    *term.State
		applyErr error
	)

	err = conn.Control(func(fd uintptr) {
		state, applyErr = apply(int(fd))
	})
	if err != nil {
		return nil, fmt.Errorf("terminal: %w", err)
	}

	if applyErr != nil {
		return nil, fmt.Errorf("terminal: %w", applyErr)
	}

	return state, nil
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

		items = append(items, local.Item(abs))
	}

	return items, nil
}
