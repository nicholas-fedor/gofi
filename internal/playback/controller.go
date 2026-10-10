// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Opener opens a queue item for decoding.
type Opener interface {
	// Open returns a decoder for item. The controller closes it when done.
	Open(ctx context.Context, item *Item) (*audio.Decoded, error)
}

// Options configures a [Controller].
type Options struct {
	// Rand shuffles the queue. Nil means a randomly seeded source.
	Rand *rand.Rand
	// Tick is how often the position is refreshed. Zero means 250 ms.
	Tick time.Duration
	// Gain configures ReplayGain until [Controller.SetReplayGain] changes it. The zero value
	// turns it off.
	Gain GainSettings
}

// command is a closure run on the controller goroutine. Commands that only read state set
// readOnly so that no snapshot is published for them.
type command struct {
	fn       func(ctx context.Context) error
	reply    chan error
	readOnly bool
}

// subscriber receives the latest snapshot. stop cancels the close scheduled for when the
// subscriber's context ends.
type subscriber struct {
	ch   chan State
	stop func() bool
}

// Controller is the single owner of playback state.
//
// All state lives on the goroutine running [Controller.Run]. Other goroutines call the
// controller's methods, which run on that goroutine and wait for the result.
type Controller struct {
	sink   audio.Sink
	opener Opener
	// reopener opens tracks partway through for seeks they cannot make in place, or is nil.
	reopener Reopener
	engine   *audio.Engine
	queue    *queue
	cmds     chan command
	done     chan struct{}
	loaded   map[*audio.Track]uint64
	retired  map[*audio.Track]bool
	// applied is the ReplayGain each loaded track plays at, with the settings it follows.
	applied map[*audio.Track]trackGain
	// failures holds why each entry that failed to open did, until it opens or is chosen again.
	// Auto advance skips these entries rather than opening them again on every command.
	failures map[uint64]error
	unsubs   chan *subscriber
	// streams holds what each live stream said about itself when it opened, by streamKey, for
	// the streams queue entries still play.
	streams map[string]Stream
	// reopening is the seek waiting for its track to reopen, or nil.
	reopening *reopen
	// reopened receives what each reopen's goroutine opened.
	reopened chan reopenResult
	// liveKey names the stream liveTitle came from, as streamKey builds it.
	liveKey string
	// liveTitle is the latest title a live stream reported.
	liveTitle string
	// ended holds the failures of streams that failed while they played, since the current
	// entry changed last.
	ended []error
	subs  []*subscriber
	state State
	// gain configures ReplayGain.
	gain GainSettings
	// seeks tracks the reopen goroutines.
	seeks sync.WaitGroup
	tick  time.Duration
	// resumeAt is where Resume starts the current entry after a Restore.
	resumeAt time.Duration
	// reopenSeq numbers the reopens, so a result can be matched to its seek.
	reopenSeq uint64
}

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

	reopener, ok := opener.(Reopener)
	if !ok {
		reopener = nil
	}

	return &Controller{
		sink:      sink,
		opener:    opener,
		engine:    engine,
		queue:     newQueue(rng),
		cmds:      make(chan command),
		unsubs:    make(chan *subscriber),
		done:      make(chan struct{}),
		loaded:    make(map[*audio.Track]uint64),
		retired:   make(map[*audio.Track]bool),
		applied:   make(map[*audio.Track]trackGain),
		failures:  make(map[uint64]error),
		ended:     nil,
		subs:      nil,
		liveKey:   "",
		liveTitle: "",
		streams:   make(map[string]Stream),
		state: State{
			Err:          nil,
			StreamTitle:  "",
			Stream:       Stream{},
			Gain:         AppliedGain{DB: 0, Peak: 0, Source: GainNone, Limited: false},
			Queue:        nil,
			Version:      0,
			Current:      0,
			Position:     0,
			Duration:     0,
			Volume:       1,
			Status:       StatusStopped,
			Repeat:       RepeatOff,
			Shuffle:      false,
			Reconnecting: false,
		},
		tick:      tick,
		resumeAt:  0,
		gain:      opts.Gain.sanitized(),
		reopener:  reopener,
		reopening: nil,
		reopened:  make(chan reopenResult),
		seeks:     sync.WaitGroup{},
		reopenSeq: 0,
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
			c.execute(ctx, &cmd)
		case sub := <-c.unsubs:
			c.unsubscribe(sub)
		case res := <-c.reopened:
			c.finishReopen(ctx, &res)
			c.syncGain()
			c.refresh()
			c.publish()
		case <-c.engine.Events():
			c.collect()
			c.syncNext(ctx)
			c.syncGain()
			c.refresh()
			c.publish()
		case <-ticker.C:
			if c.refresh() {
				c.publish()
			}
		}
	}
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

// Subscribe returns a channel that always holds the latest snapshot. Intermediate snapshots are
// dropped for slow readers. The channel is closed after ctx is canceled or the controller stops.
func (c *Controller) Subscribe(ctx context.Context) (<-chan State, error) {
	states := make(chan State, 1)

	err := c.view(ctx, func(context.Context) error {
		states <- c.snapshot()

		sub := &subscriber{ch: states, stop: nil}

		c.subs = append(c.subs, sub)

		// When ctx ends, hand the subscription back to this goroutine to close at once, even if
		// nothing is published. The handoff gives up when the controller stops.
		sub.stop = context.AfterFunc(ctx, func() {
			select {
			case c.unsubs <- sub:
			case <-c.done:
			}
		})

		return nil
	})
	if err != nil {
		return nil, err
	}

	return states, nil
}

// do runs fn on the controller goroutine, then publishes a snapshot. It returns the error from
// fn. ctx bounds only the wait. fn receives the controller's own context.
func (c *Controller) do(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: false})
}

// execute runs one command and replies to it, unless its reply comes later, then publishes a
// snapshot for a command that changes state.
//
// Parameters:
//   - ctx: the controller's context.
//   - cmd: the command.
func (c *Controller) execute(ctx context.Context, cmd *command) {
	err := cmd.fn(ctx)
	if !errors.Is(err, errDeferred) {
		cmd.reply <- err
	}

	if !cmd.readOnly {
		c.syncGain()
		c.refresh()
		c.publish()
	}
}

// publish sends a new snapshot to every subscriber.
func (c *Controller) publish() {
	c.state.Version++

	snap := c.snapshot()

	for _, sub := range c.subs {
		// Only this goroutine sends, so after draining there is room for the new value.
		select {
		case <-sub.ch:
		default:
		}

		sub.ch <- snap
	}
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

// shutdown stops playback, abandons a seek waiting for its track, closes every track, and
// closes subscriber channels.
func (c *Controller) shutdown() {
	c.cancelReopen(ErrClosed)
	c.seeks.Wait()

	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	for _, sub := range c.subs {
		sub.stop()
		close(sub.ch)
	}

	c.subs = nil
}

// snapshot returns a copy of the state that callers cannot mutate.
func (c *Controller) snapshot() State {
	st := c.state

	st.Queue = c.queue.ordered()
	st.Shuffle = c.queue.shuffle
	st.StreamTitle = ""
	st.Stream = Stream{}

	if entry, ok := c.queue.entry(st.Current); ok {
		key := streamKey(entry.Item.Source, entry.Item.Ref)
		if key == c.liveKey {
			st.StreamTitle = c.liveTitle
		}

		st.Stream = c.streams[key]
	}

	return st
}

// unsubscribe closes and forgets sub.
func (c *Controller) unsubscribe(sub *subscriber) {
	idx := slices.Index(c.subs, sub)
	if idx < 0 {
		return
	}

	c.subs = slices.Delete(c.subs, idx, idx+1)

	close(sub.ch)
}

// view runs fn on the controller goroutine without publishing a snapshot.
func (c *Controller) view(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: true})
}
