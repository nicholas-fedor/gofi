// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package debugplay plays files from the command line with keyboard controls. It exercises the
// audio engine and playback controller without the TUI.
package debugplay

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

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

const (
	// streamBuffer is how far the sink reads ahead of the device.
	streamBuffer = 150 * time.Millisecond
	// seekStep is how far the arrow keys seek.
	seekStep = 5 * time.Second
	// volumeStep is how much the volume keys change the volume.
	volumeStep = 0.1
	// keyHelp lists the controls.
	keyHelp = "space pause  n next  b back  ←/→ seek  ↑/↓ volume  r repeat  s shuffle  q quit"
)

var (
	// ErrNoFiles is returned by [Run] when no files are given.
	ErrNoFiles = errors.New("no files to play")
	// ErrNothingPlayable is returned by [Run] when none of the files can be played.
	ErrNothingPlayable = errors.New("none of the files can be played")
)

// Options configures [Run].
type Options struct {
	// Out receives status output.
	Out io.Writer
	// Paths are the files to play, in order.
	Paths []string
	// Settings supplies the output rate when SampleRate is zero.
	Settings *settings.Settings
	// SampleRate is the output rate. Zero means the audio.sample_rate setting.
	SampleRate int
}

// player is one debug play session.
type player struct {
	out   io.Writer
	ctrl  *playback.Controller
	state playback.State
}

// Run plays the files in opts until the queue ends, q is pressed, or ctx is canceled.
func Run(ctx context.Context, opts Options) error {
	if len(opts.Paths) == 0 {
		return ErrNoFiles
	}

	items := make([]playback.Item, 0, len(opts.Paths))

	for _, path := range opts.Paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("resolve %q: %w", path, err)
		}

		items = append(items, local.Item(abs))
	}

	rate := opts.SampleRate
	if rate <= 0 {
		var err error

		rate, err = opts.Settings.Int(ctx, "audio.sample_rate")
		if err != nil {
			return fmt.Errorf("debug play: %w", err)
		}
	}

	engine := audio.NewEngine(rate)

	sink, err := audio.Open(ctx, audio.Options{
		AppName:      "gofi",
		SampleRate:   rate,
		StreamBuffer: streamBuffer,
	}, engine)
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	registry := sources.NewRegistry()
	registry.Register(local.Name, &local.Source{})

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	defer wg.Wait()
	defer cancel()

	ctrl := playback.New(sink, engine, registry, playback.Options{})

	wg.Go(func() {
		_ = ctrl.Run(ctx) // Run only returns nil.
	})

	p := &player{out: opts.Out, ctrl: ctrl}

	return p.loop(ctx, items)
}

// loop plays items and handles state changes and keys until playback ends.
func (p *player) loop(ctx context.Context, items []playback.Item) error {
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

	started := false

	for {
		select {
		case <-ctx.Done():
			return nil
		case state, ok := <-states:
			if !ok {
				return nil
			}

			p.show(&state)
			started = started || state.Status == playback.StatusPlaying

			if started && state.Status == playback.StatusStopped && state.Current == 0 {
				p.linef("")

				return nil
			}
		case pressed := <-keys:
			if pressed == keyQuit {
				p.linef("")

				return nil
			}

			p.handle(ctx, pressed)
		}
	}
}

// start plays the first item that opens, reporting the ones that do not.
func (p *player) start(ctx context.Context, items []playback.Item) error {
	for i := range items {
		err := p.ctrl.Play(ctx, items, i)
		if err == nil {
			return nil
		}

		p.linef("error: %v", err)
	}

	return ErrNothingPlayable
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
		_ = readKeys(readerCtx, tty, keys) // A failed tty only disables the keys.
	})

	p.linef("%s", keyHelp)

	return func() {
		stopReader()
		readers.Wait()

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

// handle applies one control and prints any error.
func (p *player) handle(ctx context.Context, k key) {
	var err error

	switch k {
	case keyToggle:
		err = p.ctrl.Toggle(ctx)
	case keyNext:
		err = p.ctrl.Next(ctx)
	case keyPrev:
		err = p.ctrl.Prev(ctx)
	case keySeekBack:
		err = p.ctrl.Seek(ctx, p.state.Position-seekStep)
	case keySeekForward:
		err = p.ctrl.Seek(ctx, p.state.Position+seekStep)
	case keyVolumeUp:
		err = p.ctrl.SetVolume(ctx, p.state.Volume+volumeStep)
	case keyVolumeDown:
		err = p.ctrl.SetVolume(ctx, p.state.Volume-volumeStep)
	case keyRepeat:
		err = p.ctrl.SetRepeat(ctx, nextRepeat(p.state.Repeat))
	case keyShuffle:
		err = p.ctrl.SetShuffle(ctx, !p.state.Shuffle)
	case keyQuit:
	}

	if err != nil {
		p.linef("error: %v", err)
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
	_, _ = fmt.Fprintf(p.out, "\r\x1b[2K%s", statusLine(state))
}

// line prints a full line above the status line.
func (p *player) linef(format string, args ...any) {
	_, _ = fmt.Fprintf(p.out, "\r\x1b[2K"+format+"\r\n", args...)
}
