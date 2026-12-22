// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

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

// Status line text.
const (
	// percent converts a 0 to 1 volume to a percentage.
	percent = 100
	// loadingStatus takes the status's place while the current item opens.
	loadingStatus = "loading"
)

// applySetting applies a volume, repeat, or shuffle control, and does nothing for any other.
//
// Parameters:
//   - ctx: bounds the call.
//   - pressed: the control.
//
// Returns:
//   - error: the controller failure.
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

// applyTransport applies a transport control. Any other control is applied as a volume, repeat, or
// shuffle setting.
//
// Parameters:
//   - ctx: bounds the call.
//   - pressed: the control.
//
// Returns:
//   - error: the controller failure.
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
//
// Parameters:
//   - ctx: bounds the call.
//   - pressed: the control.
func (p *player) handle(ctx context.Context, pressed key) {
	err := p.applyTransport(ctx, pressed)
	if err != nil {
		p.linef("error: %v", err)
	}
}

// linef prints a full line above the status line, which is made safe to show since it comes from
// tags and errors.
//
// Parameters:
//   - layout: the format of the line, without a line break.
//   - args: the format's values.
func (p *player) linef(layout string, args ...any) {
	_, _ = fmt.Fprint(p.out, "\r\x1b[2K"+format.Printable(fmt.Sprintf(layout, args...), "")+"\r\n")
}

// listen reads the controls from the terminal and shows them. Without a usable terminal, playback
// runs without keys.
//
// Parameters:
//   - ctx: stops the key reader when it ends.
//   - keys: receives the controls.
//
// Returns:
//   - func(): stops reading and restores the terminal.
func (p *player) listen(ctx context.Context, keys chan<- key) func() {
	board, err := openKeyboard(ctx, keys)
	if err != nil {
		return func() {}
	}

	p.linef("%s", keyHelp)

	return board.close
}

// loop plays items, and handles state changes and keys until playback ends.
//
// Parameters:
//   - ctx: ends playback.
//   - items: the tracks to play.
//
// Returns:
//   - error: the failure to subscribe or to start playback, or nil once playback ends.
func (p *player) loop(ctx context.Context, items []queue.Item) error {
	states, err := p.ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	keys := make(chan key)

	stop := p.listen(ctx, keys)
	defer stop()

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
//
// Parameters:
//   - ctx: bounds the control's call.
//   - pressed: the control.
//
// Returns:
//   - bool: whether playback ends.
func (p *player) onKey(ctx context.Context, pressed key) bool {
	if pressed == keyQuit {
		p.linef("")

		return true
	}

	p.handle(ctx, pressed)

	return false
}

// onState shows a new state and reports whether playback has ended. It has at the end of the queue,
// or with nothing heard once the items tried failed to open.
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
//
// Parameters:
//   - state: the new state, which replaces the one shown before.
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
//
// Parameters:
//   - ctx: bounds the call.
//   - items: the tracks to play.
//
// Returns:
//   - error: the controller failure.
func (p *player) start(ctx context.Context, items []queue.Item) error {
	err := p.ctrl.Play(ctx, items, 0)
	if err != nil {
		return fmt.Errorf("debug play: %w", err)
	}

	return nil
}

// statusLine describes the transport state on one line.
//
// While the current item opens, the status reads loading.
//
// Parameters:
//   - state: the state to describe.
//
// Returns:
//   - string: the line, without a line break.
func statusLine(state *playback.State) string {
	status := state.Status.String()
	if state.Loading {
		status = loadingStatus
	}

	line := fmt.Sprintf(
		"%-7s %s / %s  vol %d%%",
		status,
		format.Clock(state.Position),
		format.Clock(state.Duration),
		int(math.Round(state.Volume*percent)),
	)

	if state.Repeat != queue.RepeatOff {
		line += fmt.Sprintf("  repeat %s", state.Repeat)
	}

	if state.Shuffle {
		line += "  shuffle"
	}

	return line
}
