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

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// Opener opens queue items for decoding, as the controller's one port to the sources.
type Opener interface {
	// Open returns a decoder for item. The controller closes it when done. A live stream's
	// decoder carries the stream's [audio.LiveFeed] in Live.
	Open(ctx context.Context, item *Item) (*decode.Decoded, error)
	// OpenAt opens item partway through, for seeking in a track that cannot seek in place, such
	// as a song a media server streams. It returns a decoder that starts at offset, or as near
	// it as the stream allows, with its read-ahead filled. It also returns the position in the
	// track the decoder starts at. The controller closes the decoder when done.
	OpenAt(ctx context.Context, item *Item, offset time.Duration) (*decode.Decoded, time.Duration, error)
	// CanOpenAt reports whether item's source can open it partway through at all. It must answer
	// at once, without I/O.
	CanOpenAt(item *Item) bool
	// Unavailable reports whether item is known to be unable to play, such as a video its source
	// found removed or private. Playback passes over such an item as it moves forward. It does
	// not open the item or count it toward the failures in a row that end playback. It must
	// answer at once and without I/O, since the controller asks on its own goroutine.
	Unavailable(item *Item) bool
	// Live reports whether item is a live stream, such as an internet radio station's. The
	// controller holds such a stream open only while it is about to be heard, since what it holds
	// goes stale while nobody listens. It must answer at once, without I/O.
	Live(item *Item) bool
}

// Options configures a [Controller].
type Options struct {
	// Resumer says where items resume when playback starts them without an offset of its own,
	// such as podcast episodes. Nil means every item starts from its start.
	Resumer Resumer
	// Rand shuffles the queue. Nil means a randomly seeded source.
	Rand *rand.Rand
	// Gain configures ReplayGain until [Controller.SetReplayGain] changes it. The zero value
	// turns it off.
	Gain GainSettings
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
	sink   output.DeviceSink
	opener Opener
	// resumer says where items resume, or is nil.
	resumer Resumer
	engine  *engine.Engine
	queue   *queue
	cmds    chan command
	done    chan struct{}
	loaded  map[*engine.Track]uint64
	retired map[*engine.Track]bool
	// applied is the ReplayGain each loaded track plays at, with the settings it follows.
	applied map[*engine.Track]trackGain
	// failures holds why each entry that failed to open did, until it opens or is chosen again.
	// Auto advance skips these entries rather than opening them again on every command.
	failures map[uint64]error
	unsubs   chan *subscriber
	// streams holds what each live stream said about itself when it opened. It is keyed by the
	// stream's source and ref, and holds only the streams that queue entries still play.
	streams map[string]audio.Live
	// titles holds the latest title each live stream reported. It is keyed by the stream's source
	// and ref, and holds only the streams that queue entries still play.
	titles map[string]string
	// cancels ends the context each loaded track's stream was opened under, once the track
	// closes.
	cancels map[*engine.Track]context.CancelFunc
	// reopening is the seek waiting for its track to reopen, or nil.
	reopening *reopen
	// reopened receives what each reopen's goroutine opened.
	reopened chan reopenResult
	// loading is the open of the current entry while it opens, or nil.
	loading *opening
	// ahead is the open of the entry to follow the decoding track while it opens, or nil.
	ahead *opening
	// opened receives what each open's goroutine opened.
	opened chan openResult
	// ended holds the failures of streams that failed while they played, since the current
	// entry changed last.
	ended []error
	subs  []*subscriber
	state State
	// gain configures ReplayGain.
	gain GainSettings
	// workers tracks the open and reopen goroutines and the closes of finished tracks.
	workers sync.WaitGroup
	tick    time.Duration
	// resumeAt is where Resume starts the current entry once stopped: the position a Restore
	// gave, or -1 to start it where its item resumes.
	resumeAt time.Duration
	// reopenSeq numbers the reopens, so a result can be matched to its seek.
	reopenSeq uint64
	// openGen numbers the opens, so a result can be matched to its open.
	openGen uint64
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
	// ErrNothingPlaying is returned by operations that need a current track. It is the caller's
	// mistake.
	ErrNothingPlaying = refusal.New("nothing is playing")
	// ErrNotFound is returned for a queue entry that does not exist.
	ErrNotFound = errors.New("queue entry not found")
	// ErrOpenPanic is wrapped by the failure of an entry whose source or decoder panicked while
	// it opened, such as on a malformed file.
	ErrOpenPanic = errors.New("opening the entry panicked")
)

// New returns a controller. Call [Controller.Run] to start it.
//
// Params:
//   - sink: the audio output, which must pull frames from engine. Each snapshot names its device.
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

	return &Controller{
		sink:      sink,
		opener:    opener,
		engine:    eng,
		queue:     newQueue(rng),
		cmds:      make(chan command),
		unsubs:    make(chan *subscriber),
		done:      make(chan struct{}),
		loaded:    make(map[*engine.Track]uint64),
		retired:   make(map[*engine.Track]bool),
		applied:   make(map[*engine.Track]trackGain),
		failures:  make(map[uint64]error),
		ended:     nil,
		subs:      nil,
		streams:   make(map[string]audio.Live),
		titles:    make(map[string]string),
		cancels:   make(map[*engine.Track]context.CancelFunc),
		state:     startState(),
		tick:      tick,
		resumeAt:  atResume,
		gain:      opts.Gain.sanitized(),
		resumer:   opts.Resumer,
		reopening: nil,
		reopened:  make(chan reopenResult),
		loading:   nil,
		ahead:     nil,
		opened:    make(chan openResult),
		workers:   sync.WaitGroup{},
		reopenSeq: 0,
		openGen:   0,
	}
}

// Run owns playback until ctx is canceled. When it returns, playback is stopped and every open
// has ended. Every open track is closed too.
func (c *Controller) Run(ctx context.Context) error {
	defer close(c.done)

	every := c.interval()

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	c.sink.SetVolume(c.state.Volume)
	c.publish()

	for {
		every = c.retime(ticker, every)

		select {
		case <-ctx.Done():
			c.shutdown()

			return nil
		case cmd := <-c.cmds:
			c.execute(ctx, &cmd)
		case sub := <-c.unsubs:
			c.unsubscribe(sub)
		case res := <-c.opened:
			c.finishOpen(ctx, &res)
			c.changed()
		case res := <-c.reopened:
			c.finishReopen(ctx, &res)
			c.changed()
		case <-c.engine.Events():
			c.collect()
			c.syncNext(ctx)
			c.changed()
		case <-ticker.C:
			c.onTick()
		}
	}
}

// Saved returns the part of the current snapshot that outlives the process: the queue in the
// order it was added, the play order and the current entry, as [State.Saved] gives it.
//
// Parameters:
//   - ctx: bounds the wait for the snapshot.
//
// Returns:
//   - Saved: the saved queue.
//   - error: [ErrClosed], or the cause of ctx.
func (c *Controller) Saved(ctx context.Context) (Saved, error) {
	st, err := c.State(ctx)
	if err != nil {
		return Saved{}, err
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

// changed brings the state up to date after something changed it, and publishes it.
func (c *Controller) changed() {
	c.syncGain()
	c.refresh()
	c.publish()
}

// do runs fn on the controller goroutine, then publishes a snapshot. It returns the error from
// fn. ctx bounds only the wait. fn receives the controller's own context.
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
// snapshot when either changed.
func (c *Controller) onTick() {
	titled := c.takeTitles()

	if c.refresh() || titled {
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

// shutdown stops playback and abandons a seek waiting for its track and every open. It waits
// for their goroutines, which close what they opened. Then it closes every track and waits for
// the closes. Last, it closes the subscriber channels.
func (c *Controller) shutdown() {
	c.cancelReopen(ErrClosed)
	c.cancelOpens()
	c.workers.Wait()

	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	// The tracks collect hands to the workers close before shutdown returns.
	c.workers.Wait()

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
	st.QueueVersion = c.queue.version
	st.Shuffle = c.queue.shuffle
	st.Output = c.sink.Device()
	st.StreamTitle = ""
	st.Stream = audio.Live{}

	if entry, ok := c.queue.entry(st.Current); ok {
		key := streamKey(entry.Item.Source, entry.Item.Ref)

		st.StreamTitle = c.titles[key]
		st.Stream = c.streams[key]
	}

	return st
}

// view runs fn on the controller goroutine without publishing a snapshot.
func (c *Controller) view(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: true})
}

// startState returns the state of a controller that has played nothing yet: stopped, at full
// volume, with an empty queue.
//
// Returns:
//   - State: the state.
func startState() State {
	return State{
		Err:          nil,
		StreamTitle:  "",
		Stream:       audio.Live{},
		Gain:         AppliedGain{DB: 0, Peak: 0, Source: GainNone, Limited: false},
		Queue:        nil,
		Version:      0,
		QueueVersion: 0,
		Seeks:        0,
		Current:      0,
		Position:     0,
		Duration:     0,
		Volume:       1,
		Output:       output.Device{Backend: "", Format: "", SampleRate: 0},
		Status:       StatusStopped,
		Repeat:       RepeatOff,
		Shuffle:      false,
		Reconnecting: false,
		Loading:      false,
	}
}
