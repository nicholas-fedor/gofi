// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// fakeOpener opens synthetic tracks by ref and counts opens and closes.
type fakeOpener struct {
	// damaged counts the silent frames each damaged ref played.
	damaged map[string]*atomic.Int64
	frames  map[string]int
	// lengthless names refs whose decoded stream reports no length.
	lengthless map[string]bool
	// remote names refs that stream from a server, so they cannot seek in place.
	remote map[string]bool
	// asked counts the opens asked for by ref, those that failed.
	asked map[string]int
	// held names refs whose opens wait until their channel is closed, whatever their context. An
	// open abandoned meanwhile still opens, and the controller must close what it opened.
	held map[string]chan struct{}
	// starts, when set, receives the ref of each open as it starts.
	starts chan string
	// panics names refs whose opens panic.
	panics map[string]bool
	// stuck names refs whose decoders' Close waits until their channel is closed.
	stuck map[string]chan struct{}
	// closing, when set, receives the ref of each stuck decoder as its Close starts.
	closing chan string
	// feeds names refs that play as live streams, with the feed of each one's decoder.
	feeds  map[string]*audio.LiveFeed
	opened int
	closed int
	// late counts the held opens whose context had ended by the time they were let go.
	late int
	mu   sync.Mutex
	// revisions holds the revision of the source each ref's stream comes from, by ref.
	revisions map[string]int64
}

// seqStream yields frames whose left channel is the frame index.
type seqStream struct {
	opener *fakeOpener
	ref    string
	frames int
	pos    int
}

// harness runs a controller against a fake sink driven by the test.
type harness struct {
	c      *Controller
	sink   *audiotest.Sink
	opener *fakeOpener
	stop   func()
}

// Timing of the fake device.
const (
	// testRate makes one frame one millisecond.
	testRate = 1000
	// testAhead is the fake sink read-ahead in frames.
	testAhead = 50
)

// Errors the fakes return.
var (
	// errMissing is returned by fakeOpener for a ref it does not know.
	errMissing = errors.New("missing")
	// errDevice is the sink failure injected by TestDeviceErrorStops.
	errDevice = errors.New("device lost")
)

// Stream fills samples with the next frames and reports false once the track is exhausted.
//
// Parameters:
//   - samples: the frames to fill.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream.
func (s *seqStream) Stream(samples [][2]float64) (int, bool) {
	if s.pos >= s.frames {
		return 0, false
	}

	n := min(len(samples), s.frames-s.pos)
	for i := range n {
		samples[i] = [2]float64{float64(s.pos + i), 1}
	}

	s.pos += n

	return n, true
}

// Err reports no error because a synthetic stream cannot fail.
//
// Returns:
//   - error: always nil.
func (s *seqStream) Err() error { return nil }

// Len returns the track length in frames.
//
// Returns:
//   - int: the length in frames.
func (s *seqStream) Len() int { return s.frames }

// Position returns the current read position in frames.
//
// Returns:
//   - int: the frame index.
func (s *seqStream) Position() int { return s.pos }

// Seek moves the read position to frame p.
//
// Parameters:
//   - p: the frame to move to.
//
// Returns:
//   - error: always nil.
func (s *seqStream) Seek(p int) error {
	s.pos = p

	return nil
}

// Close counts the close on the opener that produced the stream.
//
// Returns:
//   - error: always nil.
func (s *seqStream) Close() error {
	s.opener.mu.Lock()
	stuck, closing := s.opener.stuck[s.ref], s.opener.closing
	s.opener.mu.Unlock()

	if stuck != nil {
		closing <- s.ref
		<-stuck
	}

	s.opener.mu.Lock()
	defer s.opener.mu.Unlock()

	s.opener.closed++

	return nil
}

// Open returns a seekable seqStream for the item's ref, or a missing failure for an unknown ref. A
// held ref answers once the test lets it go.
//
// Parameters:
//   - ctx: ends the wait for a held ref.
//   - item: the item to open.
//
// Returns:
//   - *decode.Decoded: the decoder.
//   - error: that the ref is unknown, or ctx's end.
func (f *fakeOpener) Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error) {
	f.mu.Lock()
	gate, starts := f.held[item.Ref], f.starts
	f.mu.Unlock()

	if starts != nil {
		starts <- item.Ref
	}

	if gate != nil {
		<-gate

		if ctx.Err() != nil {
			f.mu.Lock()
			f.late++
			f.mu.Unlock()
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.asked == nil {
		f.asked = map[string]int{}
	}

	f.asked[item.Ref]++

	if f.panics[item.Ref] {
		panic("malformed header")
	}

	frames, ok := f.frames[item.Ref]
	if !ok {
		return nil, errMissing
	}

	f.opened++

	// A ref marked as having no length plays its frames but reports none, like a remote MP3 stream.
	length := frames
	if f.lengthless[item.Ref] {
		length = 0
	}

	return &decode.Decoded{
		Stream:   &seqStream{opener: f, ref: item.Ref, frames: frames},
		Format:   beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		Frames:   length,
		Seekable: length > 0 && !f.remote[item.Ref],
		Live:     f.feeds[item.Ref],
		Damaged:  f.damaged[item.Ref],
		Revision: f.revisions[item.Ref],
	}, nil
}

// OpenAt opens nothing partway through.
//
// Returns:
//   - *decode.Decoded: nil.
//   - time.Duration: 0.
//   - error: [audio.ErrNotSeekable].
func (*fakeOpener) OpenAt(context.Context, *queue.Item, time.Duration) (*decode.Decoded, time.Duration, error) {
	return nil, 0, audio.ErrNotSeekable
}

// CanOpenAt reports that the fake opens nothing partway through.
//
// Returns:
//   - bool: false.
func (*fakeOpener) CanOpenAt(*queue.Item) bool { return false }

// Unavailable reports that every item may play.
//
// Returns:
//   - bool: false.
func (*fakeOpener) Unavailable(*queue.Item) bool { return false }

// Live reports whether the item's ref has a feed.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether the ref plays as a live stream.
func (f *fakeOpener) Live(item *queue.Item) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.feeds[item.Ref] != nil
}

// tries returns how many opens of ref were asked for, those that failed.
//
// Parameters:
//   - ref: the track's ref.
//
// Returns:
//   - int: the count.
func (f *fakeOpener) tries(ref string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.asked[ref]
}

// counts returns how many tracks were opened and closed.
//
// Returns:
//   - int: how many were opened.
//   - int: how many were closed.
func (f *fakeOpener) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.opened, f.closed
}

// newHarness starts a controller on a fake sink and an opener serving a track for each ref, of the
// length in frames mapped to it. On cleanup it stops the controller and checks that every opened
// track was closed.
//
// Parameters:
//   - t: the test.
//   - frames: the length in frames of each track, by ref.
//
// Returns:
//   - *harness: the harness.
func newHarness(t *testing.T, frames map[string]int) *harness {
	t.Helper()

	opener := &fakeOpener{frames: frames}

	return newHarnessFor(t, opener, opener)
}

// newHarnessFor starts a controller on a fake sink that opens items through opener. On cleanup it
// checks that every track fake opened was closed.
//
// Parameters:
//   - t: the test.
//   - opener: opens the items.
//   - fake: the fake whose tracks are counted.
//
// Returns:
//   - *harness: the harness.
func newHarnessFor(t *testing.T, opener Opener, fake *fakeOpener) *harness {
	t.Helper()

	return newHarnessWith(t, opener, fake, nil)
}

// newHarnessWith starts a controller on a fake sink that opens items through opener. On cleanup it
// checks that every track fake opened was closed. The controller looks up where items resume
// through the [queue.Resumer], when it is not nil.
//
// Parameters:
//   - t: the test.
//   - opener: opens the items.
//   - fake: the fake whose tracks are counted.
//   - resumer: tells where items resume, or is nil.
//
// Returns:
//   - *harness: the harness.
func newHarnessWith(t *testing.T, opener Opener, fake *fakeOpener, resumer queue.Resumer) *harness {
	t.Helper()

	eng, sink := audiotest.OpenEngine(t, testRate, testAhead)
	opts := Options{Rand: rand.New(rand.NewPCG(1, 2)), Tick: time.Hour, Resumer: resumer}
	ctrl := New(sink, eng, opener, opts)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() {
		assert.NoError(t, ctrl.Run(ctx))
	})

	h := &harness{c: ctrl, sink: sink, opener: fake}
	h.stop = sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})

	t.Cleanup(func() {
		h.stop()

		opened, closed := fake.counts()
		assert.Equal(t, opened, closed, "every opened track is closed")
	})

	return h
}

// play advances the fake device by n frames and returns the settled state. It lets the opens the
// last command started end first. Then it advances in steps smaller than the read-ahead and lets
// the controller react after each.
//
// Parameters:
//   - t: the test.
//   - n: how many frames to play.
//
// Returns:
//   - State: the state.
func (h *harness) play(t *testing.T, n int) State {
	t.Helper()

	h.settle(t)

	for n > 0 {
		step := min(n, testAhead/2)
		h.sink.Advance(step)
		h.settle(t)

		n -= step
	}

	return h.settle(t)
}

// titles takes the titles the live streams set and returns the settled state.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - State: the state.
func (h *harness) titles(t *testing.T) State {
	t.Helper()

	h.settle(t)
	require.NoError(t, h.c.do(t.Context(), func(context.Context) error {
		h.c.streams.Take(h.c.tracks.All(), h.c.queue)

		return nil
	}))

	return h.settle(t)
}

// queuedNext returns the ID of the entry the engine has opened to follow the decoding one, even
// when that entry has left the queue, or 0 when none.
//
// It waits for the opens the last command started to end. Then, unlike settle, it reads the engine
// as they left it, without syncing the next track first.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - uint64: the entry's ID, or 0.
func (h *harness) queuedNext(t *testing.T) uint64 {
	t.Helper()

	deadline := time.Now().Add(eventually)

	for {
		var id uint64

		opening := false

		err := h.c.view(t.Context(), func(context.Context) error {
			opening = h.c.jobs.Loading() != nil || h.c.jobs.Ahead() != nil

			if _, next := h.c.engine.Tracks(); next != nil {
				id = h.c.tracks.ID(next)
			}

			return nil
		})
		require.NoError(t, err)

		if !opening {
			return id
		}

		require.True(t, time.Now().Before(deadline), "the opens never ended")
		time.Sleep(time.Millisecond)
	}
}

// settle processes finished tracks synchronously and waits until no open is under way.
//
// Then it returns the state. The fake opens answer at once, so after settle the controller stands
// as it did when opens ran on its own goroutine. It fails the test when the opens do not end within
// 5 seconds.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - State: the state.
func (h *harness) settle(t *testing.T) State {
	t.Helper()

	deadline := time.Now().Add(eventually)

	for {
		opening := false

		err := h.c.do(t.Context(), func(ctx context.Context) error {
			h.c.collect()
			h.c.syncNext(ctx)

			opening = h.c.jobs.Loading() != nil || h.c.jobs.Ahead() != nil

			return nil
		})
		require.NoError(t, err)

		if !opening {
			break
		}

		require.True(t, time.Now().Before(deadline), "the opens never ended")
		time.Sleep(time.Millisecond)
	}

	st, err := h.c.State(t.Context())
	require.NoError(t, err)

	return st
}

// tick runs the controller's tick and returns the settled state.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - State: the state.
func (h *harness) tick(t *testing.T) State {
	t.Helper()

	require.NoError(t, h.c.do(t.Context(), func(ctx context.Context) error {
		h.c.onTick(ctx)

		return nil
	}))

	return h.settle(t)
}

// items returns a queue item from the test source for each ref.
//
// Parameters:
//   - refs: the refs.
//
// Returns:
//   - []queue.Item: the items.
func items(refs ...string) []queue.Item {
	out := make([]queue.Item, 0, len(refs))
	for _, ref := range refs {
		out = append(out, queue.Item{Source: "test", Ref: ref, Title: ref})
	}

	return out
}

// uniform returns track lengths for fakeOpener that give every ref the same number of frames.
//
// Parameters:
//   - frames: the length in frames.
//   - refs: the refs.
//
// Returns:
//   - map[string]int: the lengths, by ref.
func uniform(frames int, refs ...string) map[string]int {
	out := make(map[string]int, len(refs))
	for _, ref := range refs {
		out[ref] = frames
	}

	return out
}

// current returns the ref of the entry being heard, or "" when none.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - string: the ref, or empty.
func current(st *State) string {
	if idx := st.Index(); idx >= 0 {
		return st.Queue[idx].Item.Ref
	}

	return ""
}

// entryIDs returns the IDs of the queue entries in play order.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - []uint64: the IDs.
func entryIDs(st *State) []uint64 {
	out := make([]uint64, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, e.ID)
	}

	return out
}

// refs returns the refs of the queue entries in play order.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - []string: the refs.
func refs(st *State) []string {
	out := make([]string, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, e.Item.Ref)
	}

	return out
}

// waitState settles the controller until its state passes check, and fails the test when it does
// not within 5 seconds.
//
// Parameters:
//   - t: the test.
//   - check: the condition to wait for.
//
// Returns:
//   - State: the state that passed it.
func (h *harness) waitState(t *testing.T, check func(st *State) bool) State {
	t.Helper()

	deadline := time.Now().Add(eventually)

	for {
		st := h.settle(t)
		if check(&st) {
			return st
		}

		if time.Now().After(deadline) {
			require.FailNow(t, "the state never matched", "last state: %+v", st)
		}

		time.Sleep(time.Millisecond)
	}
}
