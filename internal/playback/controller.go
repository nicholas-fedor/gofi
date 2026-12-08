// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// Opener opens queue items for decoding, as the controller's one port to the sources.
type Opener interface {
	open.ItemOpener

	// Unavailable reports whether item is known to be unable to play, such as a video its source
	// found removed or private. Playback passes over such an item as it moves forward. It does
	// not open the item or count it toward the failures in a row that end playback. It must
	// answer at once and without I/O, since the controller asks on its own goroutine.
	Unavailable(item *queue.Item) bool
	// Live reports whether item is a live stream, such as an internet radio station's. The
	// controller holds such a stream open only while it is about to be heard, since what it holds
	// goes stale while nobody listens. It must answer at once, without I/O.
	Live(item *queue.Item) bool
}

// Options configures a [Controller].
type Options struct {
	// Resumer says where items resume when playback starts them without an offset of its own,
	// such as podcast episodes. Nil means every item starts from its start.
	Resumer queue.Resumer
	// Rand shuffles the queue. Nil means a randomly seeded source.
	Rand *rand.Rand
	// Gain configures ReplayGain until [Controller.SetReplayGain] changes it. The zero value
	// turns it off.
	Gain replaygain.Settings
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

// Controller is the one owner of playback state.
//
// Only the goroutine running [Controller.Run] reads and writes the state. Other goroutines call
// the controller's methods, which run on that goroutine and wait for the result.
type Controller struct {
	sink   output.DeviceSink
	opener Opener
	engine *engine.Engine
	queue  *queue.Queue
	cmds   chan command
	done   chan struct{}
	// tracks keeps the loaded tracks, the entry each one plays and its stream's context.
	tracks *open.Tracks
	// failures holds why each entry that failed to open did, until it opens or is chosen again.
	// Auto advance skips these entries rather than opening them again on every command.
	failures map[uint64]error
	// streams keeps what each live stream the queue plays said about itself.
	streams *open.Streams
	// jobs runs the opens of the current entry and of the entry to follow it, and the reopen of a
	// seek.
	jobs *open.Jobs
	// gains keeps the ReplayGain settings and the gain each loaded track plays at.
	gains *replaygain.Tracks
	// workers tracks the open and reopen goroutines and the closes of finished tracks.
	workers *sync.WaitGroup
	// ended holds the failures of streams that failed while they played, since the current
	// entry changed last.
	ended []error
	// subs hands each snapshot to the subscribers.
	subs  *subscribers
	state State
	tick  time.Duration
	// resumeAt is where Resume starts the current entry once stopped: the position a Restore
	// gave, or -1 to start it where its item resumes.
	resumeAt time.Duration
}

// Runner runs until ctx is canceled, as [Controller.Run] does.
type Runner interface {
	// Run runs until ctx is canceled.
	Run(ctx context.Context) error
}

// Refresh timing.
const (
	// defaultTick is how often the position is refreshed while playing.
	defaultTick = 250 * time.Millisecond
	// idleTicks is how many ticks pass between refreshes while nothing plays, when a refresh
	// only notices a device failure.
	idleTicks = 4
)

var (
	// ErrClosed is returned by controller methods after [Controller.Run] has returned.
	ErrClosed = errors.New("playback controller closed")
	// ErrNotFound is returned for a queue entry that does not exist.
	ErrNotFound = errors.New("queue entry not found")
)

// The controller opens items through the opener that decodes them from their sources.
var _ Opener = (*open.Opener)(nil)

// errDeferred is returned by a command whose reply is sent later, when work it started on
// another goroutine finishes. The command loop does not reply for it.
var errDeferred = errors.New("reply deferred")

// The controller is what [Supervise] runs.
var _ Runner = (*Controller)(nil)

// New returns a controller. Call [Controller.Run] to start it.
//
// Parameters:
//   - sink: the audio output, which must pull frames from the engine. Each snapshot has its device.
//   - eng: the audio engine.
//   - opener: opens queue items.
//   - opts: optional settings.
//
// Returns:
//   - The controller.
func New(sink output.DeviceSink, eng *engine.Engine, opener Opener, opts Options) *Controller {
	rng := opts.Rand
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // Shuffle only.
	}

	tick := opts.Tick
	if tick <= 0 {
		tick = defaultTick
	}

	workers, done := &sync.WaitGroup{}, make(chan struct{})

	return &Controller{
		sink:     sink,
		opener:   opener,
		engine:   eng,
		queue:    queue.New(rng),
		cmds:     make(chan command),
		done:     done,
		failures: make(map[uint64]error),
		ended:    nil,
		subs:     newSubscribers(done),
		streams:  open.NewStreams(),
		tracks:   open.NewTracks(workers),
		state:    startState(),
		tick:     tick,
		jobs:     open.NewJobs(opener, opts.Resumer, workers),
		resumeAt: open.AtResume,
		gains:    replaygain.NewTracks(opts.Gain),
		workers:  workers,
	}
}

// Run owns playback until ctx is canceled. When it returns, playback is stopped and every open
// has ended. Every open track is closed too.
func (c *Controller) Run(ctx context.Context) error {
	defer close(c.done)

	every := c.interval()

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	c.sink.SetVolume(c.state.OutputVolume())
	c.publish()

	for {
		every = c.retime(ticker, every)

		select {
		case <-ctx.Done():
			c.shutdown()

			return nil
		case cmd := <-c.cmds:
			c.execute(ctx, &cmd)
		case sub := <-c.subs.leaving:
			c.subs.remove(sub)
		case res := <-c.jobs.Opened():
			c.finishOpen(ctx, &res)
			c.changed()
		case res := <-c.jobs.Reopened():
			c.finishReopen(ctx, &res)
			c.changed()
		case <-c.engine.Events():
			c.collect()
			c.syncNext(ctx)
			c.changed()
		case <-ticker.C:
			c.onTick(ctx)
		}
	}
}

// Saved returns the part of the current snapshot that is restored on the next start: the queue in
// the order it was added, the play order and the current entry, as [State.Saved] gives it.
//
// Parameters:
//   - ctx: bounds the wait for the snapshot.
//
// Returns:
//   - Saved: the saved queue.
//   - error: [ErrClosed], or the cause of ctx.
func (c *Controller) Saved(ctx context.Context) (queue.Saved, error) {
	st, err := c.State(ctx)
	if err != nil {
		return queue.Saved{}, err
	}

	return st.Saved(), nil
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

// Supervise runs ctrl until ctx is canceled, and logs why it stopped if it failed.
//
// Parameters:
//   - ctx: cancellation for the controller.
//   - ctrl: the controller, such as a [Controller].
//   - log: the logger for the failure.
func Supervise(ctx context.Context, ctrl Runner, log *zerolog.Logger) {
	err := ctrl.Run(ctx)
	if err != nil {
		log.Error().Err(err).Msg("controller stopped")
	}
}

// changed brings the state up to date after a change to it, and publishes it.
func (c *Controller) changed() {
	c.syncGain()
	c.refresh()
	c.publish()
}

// do runs a function on the controller goroutine with the controller's own context, then
// publishes a snapshot. It returns the function's error. The caller's context bounds only the wait.
func (c *Controller) do(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: false})
}

// execute runs one command and replies to it, unless its reply comes later. Then it publishes
// a snapshot for a command that changes state.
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
		c.changed()
	}
}

// interval returns how often the position is refreshed now: every tick while playing, and every
// 4 ticks otherwise.
//
// Returns:
//   - [time.Duration]: the refresh interval.
func (c *Controller) interval() time.Duration {
	if c.state.Status == StatusPlaying {
		return c.tick
	}

	return c.tick * idleTicks
}

// onTick takes the titles the live streams set and refreshes the position. It publishes a
// snapshot when either changed, and on every tick while the sleep timer is set for a time. Once
// that time comes, it pauses playback and turns the timer off.
//
// Parameters:
//   - ctx: bounds the pause, which reopens a live stream paused.
func (c *Controller) onTick(ctx context.Context) {
	if c.state.Sleep.Due(time.Now()) {
		c.state.Sleep = sleep.Timer{At: time.Time{}, TrackEnd: false}

		err := c.pausePlayback(ctx)
		if err != nil {
			c.state.Err = err
		}

		c.changed()

		return
	}

	titled := c.streams.Take(c.tracks.All(), c.queue)
	timed := !c.state.Sleep.At.IsZero()

	// A timer for a time counts down while playback is paused too, and each tick is published.
	if c.refresh() || titled || timed {
		c.publish()
	}
}

// retime sets ticker to the refresh interval of the state now, since the position moves only
// while playing.
//
// Parameters:
//   - ticker: the refresh ticker.
//   - every: the interval ticker runs at.
//
// Returns:
//   - [time.Duration]: the interval ticker runs at now.
func (c *Controller) retime(ticker *time.Ticker, every time.Duration) time.Duration {
	want := c.interval()
	if want != every {
		ticker.Reset(want)
	}

	return want
}

// send passes a command to the controller goroutine and waits for its result.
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

// shutdown stops playback and abandons a seek waiting for its track and every open. It waits
// for their goroutines, which close what they opened. Then it closes every track and waits for
// the closes. Last, it closes the subscriber channels.
func (c *Controller) shutdown() {
	c.jobs.CancelReopen(ErrClosed)
	c.jobs.CancelOpens()
	c.workers.Wait()

	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	// The tracks collect hands to the workers close before shutdown returns.
	c.workers.Wait()

	c.subs.closeAll()
}

// view runs a function on the controller goroutine without publishing a snapshot.
func (c *Controller) view(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: true})
}
