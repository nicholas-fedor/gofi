// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// defaultTick is how often the position is refreshed while playing.
const defaultTick = 250 * time.Millisecond

var (
	// ErrClosed is returned by controller methods after [Controller.Run] has returned.
	ErrClosed = errors.New("playback controller closed")
	// ErrNothingPlaying is returned by operations that need a current track.
	ErrNothingPlaying = errors.New("nothing is playing")
	// ErrNotFound is returned for a queue entry that does not exist.
	ErrNotFound = errors.New("queue entry not found")
)

// Opener opens a queue item for decoding.
type Opener interface {
	// Open returns a decoder for item. The controller closes it when done.
	Open(ctx context.Context, item Item) (*audio.Decoded, error)
}

// Options configures a [Controller].
type Options struct {
	// Rand shuffles the queue. Nil means a randomly seeded source.
	Rand *rand.Rand
	// Tick is how often the position is refreshed. Zero means 250 ms.
	Tick time.Duration
}

// command is a closure run on the controller goroutine. Commands that only read state set
// readOnly so that no snapshot is published for them.
type command struct {
	fn       func(ctx context.Context) error
	reply    chan error
	readOnly bool
}

// subscriber receives the latest snapshot. done is the subscriber context's Done channel.
type subscriber struct {
	done <-chan struct{}
	ch   chan State
}

// Controller is the single owner of playback state.
//
// All state lives on the goroutine running [Controller.Run]. Other goroutines call the
// controller's methods, which run on that goroutine and wait for the result.
type Controller struct {
	sink    audio.Sink
	opener  Opener
	engine  *audio.Engine
	queue   *queue
	cmds    chan command
	done    chan struct{}
	loaded  map[*audio.Track]uint64
	retired map[*audio.Track]bool
	subs    []subscriber
	state   State
	tick    time.Duration
}

// New returns a controller. Call [Controller.Run] to start it.
//
// Params:
//   - sink: the audio output, which must pull frames from engine.
//   - engine: the audio engine.
//   - opener: opens queue items.
//   - opts: optional settings.
//
// Returns:
//   - The controller.
func New(sink audio.Sink, engine *audio.Engine, opener Opener, opts Options) *Controller {
	rng := opts.Rand
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // Shuffle only.
	}

	tick := opts.Tick
	if tick <= 0 {
		tick = defaultTick
	}

	return &Controller{
		sink:    sink,
		opener:  opener,
		engine:  engine,
		queue:   newQueue(rng),
		cmds:    make(chan command),
		done:    make(chan struct{}),
		loaded:  make(map[*audio.Track]uint64),
		retired: make(map[*audio.Track]bool),
		state:   State{Volume: 1},
		tick:    tick,
	}
}

// Run owns playback until ctx is canceled. On return, playback is stopped and every open track
// is closed.
func (c *Controller) Run(ctx context.Context) error {
	defer close(c.done)

	ticker := time.NewTicker(c.tick)
	defer ticker.Stop()

	c.sink.SetVolume(c.state.Volume)
	c.publish()

	for {
		select {
		case <-ctx.Done():
			c.shutdown()

			return nil
		case cmd := <-c.cmds:
			cmd.reply <- cmd.fn(ctx)

			if !cmd.readOnly {
				c.refresh()
				c.publish()
			}
		case <-c.engine.Events():
			c.collect()
			c.syncNext(ctx)
			c.refresh()
			c.publish()
		case <-ticker.C:
			if c.refresh() {
				c.publish()
			}
		}
	}
}

// do runs fn on the controller goroutine, then publishes a snapshot. It returns the error from
// fn. ctx bounds only the wait. fn receives the controller's own context.
func (c *Controller) do(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1)})
}

// view runs fn on the controller goroutine without publishing a snapshot.
func (c *Controller) view(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: true})
}

// send hands cmd to the controller goroutine and waits for its result.
func (c *Controller) send(ctx context.Context, cmd command) error {
	// A select with several ready cases picks one at random, so check cancellation first.
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("playback: %w", err)
	}

	select {
	case c.cmds <- cmd:
	case <-ctx.Done():
		return fmt.Errorf("playback: %w", ctx.Err())
	case <-c.done:
		return ErrClosed
	}

	select {
	case err := <-cmd.reply:
		return err
	case <-ctx.Done():
		return fmt.Errorf("playback: %w", ctx.Err())
	case <-c.done:
		return ErrClosed
	}
}

// Subscribe returns a channel that always holds the latest snapshot. Intermediate snapshots are
// dropped for slow readers. The channel is closed after ctx is canceled or the controller stops.
func (c *Controller) Subscribe(ctx context.Context) (<-chan State, error) {
	states := make(chan State, 1)

	err := c.view(ctx, func(context.Context) error {
		states <- c.snapshot()

		c.subs = append(c.subs, subscriber{done: ctx.Done(), ch: states})

		return nil
	})
	if err != nil {
		return nil, err
	}

	return states, nil
}

// State returns the current snapshot.
func (c *Controller) State(ctx context.Context) (State, error) {
	var snap State

	err := c.view(ctx, func(context.Context) error {
		snap = c.snapshot()

		return nil
	})
	if err != nil {
		return State{}, err
	}

	return snap, nil
}

// snapshot returns a copy of the state that callers cannot mutate.
func (c *Controller) snapshot() State {
	st := c.state
	st.Queue = c.queue.ordered()
	st.Shuffle = c.queue.shuffle

	return st
}

// publish sends a new snapshot to every subscriber and drops finished subscribers.
func (c *Controller) publish() {
	c.state.Version++
	snap := c.snapshot()

	live := c.subs[:0]

	for _, sub := range c.subs {
		select {
		case <-sub.done:
			close(sub.ch)

			continue
		default:
		}

		// Only this goroutine sends, so after draining there is room for the new value.
		select {
		case <-sub.ch:
		default:
		}

		sub.ch <- snap

		live = append(live, sub)
	}

	c.subs = live
}

// shutdown stops playback, closes every track, and closes subscriber channels.
func (c *Controller) shutdown() {
	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	for _, sub := range c.subs {
		close(sub.ch)
	}

	c.subs = nil
}
