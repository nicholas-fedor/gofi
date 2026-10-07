// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
)

const (
	// testRate makes one frame one millisecond.
	testRate = 1000
	// testAhead is the fake sink read-ahead in frames.
	testAhead = 50
)

var (
	errMissing = errors.New("missing")
	errDevice  = errors.New("device lost")
)

// fakeOpener opens synthetic tracks by ref and counts opens and closes.
type fakeOpener struct {
	frames map[string]int
	opened int
	closed int
	mu     sync.Mutex
}

// seqStream yields frames whose left channel is the frame index.
type seqStream struct {
	opener *fakeOpener
	frames int
	pos    int
}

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

func (s *seqStream) Err() error    { return nil }
func (s *seqStream) Len() int      { return s.frames }
func (s *seqStream) Position() int { return s.pos }

func (s *seqStream) Seek(p int) error {
	s.pos = p

	return nil
}

func (s *seqStream) Close() error {
	s.opener.mu.Lock()
	defer s.opener.mu.Unlock()

	s.opener.closed++

	return nil
}

func (f *fakeOpener) Open(_ context.Context, item *Item) (*audio.Decoded, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	frames, ok := f.frames[item.Ref]
	if !ok {
		return nil, errMissing
	}

	f.opened++

	return &audio.Decoded{
		Stream:   &seqStream{opener: f, frames: frames},
		Format:   beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		Codec:    audio.CodecFLAC,
		Frames:   frames,
		Seekable: true,
	}, nil
}

func (f *fakeOpener) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.opened, f.closed
}

// harness runs a controller against a fake sink driven by the test.
type harness struct {
	c      *Controller
	sink   *audiotest.Sink
	opener *fakeOpener
	stop   func()
}

func newHarness(t *testing.T, frames map[string]int) *harness {
	t.Helper()

	engine := audio.NewEngine(testRate)
	sink := audiotest.NewSink(engine, testRate, testAhead)
	opener := &fakeOpener{frames: frames}
	ctrl := New(sink, engine, opener, Options{Rand: rand.New(rand.NewPCG(1, 2)), Tick: time.Hour})

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() {
		assert.NoError(t, ctrl.Run(ctx))
	})

	h := &harness{c: ctrl, sink: sink, opener: opener}
	h.stop = sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})

	t.Cleanup(func() {
		h.stop()

		opened, closed := opener.counts()
		assert.Equal(t, opened, closed, "every opened track is closed")
	})

	return h
}

// play advances the fake device by n frames and returns the settled state. It advances in steps
// smaller than the read-ahead and lets the controller react after each, as it would in real time.
func (h *harness) play(t *testing.T, n int) State {
	t.Helper()

	for n > 0 {
		step := min(n, testAhead/2)
		h.sink.Advance(step)
		h.settle(t)

		n -= step
	}

	return h.settle(t)
}

// settle processes finished tracks synchronously and returns the state.
func (h *harness) settle(t *testing.T) State {
	t.Helper()

	err := h.c.do(t.Context(), func(ctx context.Context) error {
		h.c.collect()
		h.c.syncNext(ctx)

		return nil
	})
	require.NoError(t, err)

	st, err := h.c.State(t.Context())
	require.NoError(t, err)

	return st
}

func items(refs ...string) []Item {
	out := make([]Item, 0, len(refs))
	for _, ref := range refs {
		out = append(out, Item{Source: "test", Ref: ref, Title: ref})
	}

	return out
}

// current returns the ref of the entry being heard, or "" when none.
func current(st *State) string {
	if idx := st.Index(); idx >= 0 {
		return st.Queue[idx].Item.Ref
	}

	return ""
}

func TestPlayAdvancesThroughQueue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 100, "b": 100, "c": 100})
	require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c"), 0))

	st := h.settle(t)
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Equal(t, "a", current(&st))
	assert.Equal(t, 100*time.Millisecond, st.Duration)
	assert.True(t, h.sink.Playing())

	st = h.play(t, 150)
	assert.Equal(t, "b", current(&st))
	assert.Equal(t, 50*time.Millisecond, st.Position)

	st = h.play(t, 200)
	assert.Equal(t, StatusStopped, st.Status, "the queue ended")
	assert.Empty(t, current(&st))
	assert.False(t, h.sink.Playing())
}

func TestNextAndPrev(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 10000, "b": 10000, "c": 10000})
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 0))

	require.NoError(t, h.c.Next(ctx))
	assert.Equal(t, "b", current(new(h.settle(t))))

	st := h.play(t, 4000)
	require.Equal(t, 4*time.Second, st.Position)

	require.NoError(t, h.c.Prev(ctx))

	st = h.settle(t)
	assert.Equal(t, "b", current(&st), "prev restarts a track past the threshold")
	assert.Zero(t, st.Position)

	require.NoError(t, h.c.Prev(ctx))
	assert.Equal(t, "a", current(new(h.settle(t))))

	require.NoError(t, h.c.Prev(ctx))
	assert.Equal(t, "a", current(new(h.settle(t))), "prev on the first entry restarts it")

	require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 2))
	require.NoError(t, h.c.Next(ctx))
	assert.Equal(t, StatusStopped, h.settle(t).Status, "next on the last entry stops")
}

func TestRepeat(t *testing.T) {
	t.Parallel()

	t.Run("one repeats until skipped", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100, "b": 100})
		require.NoError(t, h.c.SetRepeat(ctx, RepeatOne))
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

		st := h.play(t, 250)
		assert.Equal(t, "a", current(&st))
		assert.Equal(t, 50*time.Millisecond, st.Position)
		assert.Equal(t, RepeatOne, st.Repeat)

		require.NoError(t, h.c.Next(ctx))
		assert.Equal(t, "b", current(new(h.settle(t))))
	})

	t.Run("all wraps around", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100, "b": 100})
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))
		require.NoError(t, h.c.SetRepeat(ctx, RepeatAll))

		st := h.play(t, 250)
		assert.Equal(t, "a", current(&st))
		assert.Equal(t, StatusPlaying, st.Status)
	})

	t.Run("turning repeat off drops the queued wrap", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 100})
		require.NoError(t, h.c.SetRepeat(ctx, RepeatOne))
		require.NoError(t, h.c.Play(ctx, items("a"), 0))
		require.NoError(t, h.c.SetRepeat(ctx, RepeatOff))

		assert.Equal(t, StatusStopped, h.play(t, 200).Status)
	})
}

func TestShuffle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	frames := map[string]int{"a": 1000, "b": 1000, "c": 1000, "d": 1000, "e": 1000}
	h := newHarness(t, frames)

	require.NoError(t, h.c.SetShuffle(ctx, true))
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d", "e"), 2))

	st := h.settle(t)
	assert.True(t, st.Shuffle)
	assert.Equal(t, "c", current(&st))
	assert.Equal(t, 0, st.Index(), "the chosen entry plays first")
	assert.ElementsMatch(t, []string{"a", "b", "c", "d", "e"}, refs(&st))

	require.NoError(t, h.c.SetShuffle(ctx, false))

	st = h.settle(t)
	assert.Equal(t, []string{"a", "b", "c", "d", "e"}, refs(&st))
	assert.Equal(t, "c", current(&st))
}

func refs(st *State) []string {
	out := make([]string, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, e.Item.Ref)
	}

	return out
}

func TestRemove(t *testing.T) {
	t.Parallel()

	t.Run("queued next", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 1000, "b": 1000, "c": 1000})
		require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 0))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Queue[1].ID))

		st = h.play(t, 1100)
		assert.Equal(t, []string{"a", "c"}, refs(&st))
		assert.Equal(t, "c", current(&st))
	})

	t.Run("before current", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 1000, "b": 1000, "c": 1000})
		require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 1))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Queue[0].ID))

		st = h.play(t, 100)
		assert.Equal(t, "b", current(&st))
		assert.Equal(t, 0, st.Index())
		assert.Equal(t, 100*time.Millisecond, st.Position, "playback is not interrupted")
	})

	t.Run("current", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		h := newHarness(t, map[string]int{"a": 1000, "b": 1000})
		require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

		st := h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Current))
		assert.Equal(t, "b", current(new(h.settle(t))))

		st = h.settle(t)
		require.NoError(t, h.c.Remove(ctx, st.Current))

		st = h.settle(t)
		assert.Equal(t, StatusStopped, st.Status)
		assert.Empty(t, st.Queue)
	})

	t.Run("unknown", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{"a": 1000})
		require.NoError(t, h.c.Play(t.Context(), items("a"), 0))
		require.ErrorIs(t, h.c.Remove(t.Context(), 999), ErrNotFound)
	})
}

func TestJump(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000, "b": 1000, "c": 1000})
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c"), 0))

	st := h.settle(t)
	require.NoError(t, h.c.Jump(ctx, st.Queue[2].ID))

	st = h.settle(t)
	assert.Equal(t, "c", current(&st))
	assert.Equal(t, []string{"a", "b", "c"}, refs(&st), "jumping keeps the queue")
	require.ErrorIs(t, h.c.Jump(ctx, 999), ErrNotFound)
}

func TestSeek(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 10000})

	require.ErrorIs(t, h.c.Seek(ctx, time.Second), ErrNothingPlaying)

	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	h.play(t, 100)

	require.NoError(t, h.c.Seek(ctx, 5*time.Second))
	assert.Equal(t, 5*time.Second, h.settle(t).Position)
	assert.Equal(t, 5100*time.Millisecond, h.play(t, 100).Position)

	require.NoError(t, h.c.Pause(ctx))
	require.NoError(t, h.c.Seek(ctx, 2*time.Second))

	st := h.settle(t)
	assert.Equal(t, 2*time.Second, st.Position)
	assert.Equal(t, StatusPaused, st.Status, "seeking keeps a paused track paused")
	assert.False(t, h.sink.Playing())
}

func TestSeekAfterEngineMovedOn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 100, "b": 1000})
	require.NoError(t, h.c.Play(ctx, items("a", "b"), 0))

	// The engine has decoded past the end of a, but a is still being heard.
	st := h.play(t, 80)
	require.Equal(t, "a", current(&st))

	require.NoError(t, h.c.Seek(ctx, 20*time.Millisecond))

	st = h.settle(t)
	assert.Equal(t, "a", current(&st))
	assert.Equal(t, 20*time.Millisecond, st.Position)
	assert.Equal(t, "b", current(new(h.play(t, 100))))
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()

	t.Run("manual play reports the error", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{})
		err := h.c.Play(t.Context(), items("gone"), 0)
		require.ErrorIs(t, err, errMissing)

		st := h.settle(t)
		require.ErrorIs(t, st.Err, errMissing)
		assert.Equal(t, StatusStopped, st.Status)
	})

	t.Run("auto advance skips it", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{"a": 100, "c": 100})
		require.NoError(t, h.c.Play(t.Context(), items("a", "gone", "c"), 0))

		st := h.play(t, 150)
		assert.Equal(t, "c", current(&st))
		require.ErrorIs(t, st.Err, errMissing)
	})

	t.Run("empty queue", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t, map[string]int{})
		require.ErrorIs(t, h.c.Play(t.Context(), nil, 0), ErrNotFound)
		require.ErrorIs(t, h.c.Resume(t.Context()), ErrNothingPlaying)
		require.ErrorIs(t, h.c.Prev(t.Context()), ErrNothingPlaying)
	})
}

func TestDeviceErrorStops(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))

	h.sink.SetErr(errDevice)

	st := h.settle(t)
	assert.Equal(t, StatusStopped, st.Status)
	require.ErrorIs(t, st.Err, errDevice)
}

func TestTransportAndVolume(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000, "b": 1000})
	require.NoError(t, h.c.Add(ctx, items("a", "b")))
	require.NoError(t, h.c.Resume(ctx), "resume when stopped starts the queue")
	assert.Equal(t, "a", current(new(h.settle(t))))

	require.NoError(t, h.c.Toggle(ctx))
	assert.Equal(t, StatusPaused, h.settle(t).Status)
	assert.False(t, h.sink.Playing())

	require.NoError(t, h.c.Pause(ctx))
	require.NoError(t, h.c.Toggle(ctx))
	assert.Equal(t, StatusPlaying, h.settle(t).Status)
	require.NoError(t, h.c.Resume(ctx))

	require.NoError(t, h.c.Stop(ctx))

	st := h.settle(t)
	assert.Equal(t, StatusStopped, st.Status)
	assert.Equal(t, "a", current(&st), "stop keeps the current entry")

	require.NoError(t, h.c.Resume(ctx))
	assert.Equal(t, "a", current(new(h.settle(t))))

	require.NoError(t, h.c.SetVolume(ctx, 1.5))
	assert.InDelta(t, 1.0, h.sink.Volume(), 0)
	require.NoError(t, h.c.SetVolume(ctx, -1))
	assert.InDelta(t, 0.0, h.settle(t).Volume, 0)
	require.NoError(t, h.c.SetVolume(ctx, 0.4))
	assert.InDelta(t, 0.4, h.sink.Volume(), 0)
}

func TestSubscribe(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	h := newHarness(t, map[string]int{"a": 1000})

	subCtx, cancelSub := context.WithCancel(ctx)
	states, err := h.c.Subscribe(subCtx)
	require.NoError(t, err)

	first := <-states
	assert.Equal(t, StatusStopped, first.Status)

	require.NoError(t, h.c.Play(ctx, items("a"), 0))
	require.NoError(t, h.c.SetVolume(ctx, 0.5))

	latest, err := h.c.State(ctx)
	require.NoError(t, err)

	got := <-states
	assert.Equal(t, latest.Version, got.Version, "slow subscribers get only the latest state")
	assert.InDelta(t, 0.5, got.Volume, 0)

	// Nothing is published after the cancel, and the channel still closes.
	cancelSub()

	closed := make(chan struct{})

	go func() {
		for range states {
		}

		close(closed)
	}()

	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("a canceled subscription is not closed")
	}
}

func TestClosedController(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))

	states, err := h.c.Subscribe(t.Context())
	require.NoError(t, err)

	h.stop()

	for range states {
	}

	require.ErrorIs(t, h.c.Next(t.Context()), ErrClosed)
	_, err = h.c.State(t.Context())
	require.ErrorIs(t, err, ErrClosed)
	assert.False(t, h.sink.Playing())
}

func TestCanceledCaller(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, h.c.Stop(ctx), context.Canceled)
}

// TestRapidSkipsAreRaceFree skips and seeks while the device plays on another goroutine. Run
// with -race.
func TestRapidSkipsAreRaceFree(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	frames := map[string]int{"a": 2000, "b": 2000, "c": 2000, "d": 2000, "e": 2000}
	h := newHarness(t, frames)
	require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d", "e"), 0))

	stop := make(chan struct{})

	var wg sync.WaitGroup

	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				h.sink.Advance(64)
			}
		}
	})

	for i := range 10 {
		require.NoError(t, h.c.Next(ctx))

		err := h.c.Seek(ctx, time.Duration(i)*50*time.Millisecond)
		if err != nil {
			require.ErrorIs(t, err, ErrNothingPlaying)
		}

		// The device goroutine can play through the whole queue, so there may be nothing left.
		err = h.c.Prev(ctx)
		if err != nil {
			require.ErrorIs(t, err, ErrNothingPlaying)
		}
	}

	close(stop)
	wg.Wait()

	st := h.settle(t)
	assert.Contains(t, []Status{StatusPlaying, StatusStopped}, st.Status)
}

func TestStrings(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "playing", StatusPlaying.String())
	assert.Equal(t, "paused", StatusPaused.String())
	assert.Equal(t, "stopped", StatusStopped.String())
	assert.Equal(t, "unknown", Status(9).String())
	assert.Equal(t, "all", RepeatAll.String())
	assert.Equal(t, "one", RepeatOne.String())
	assert.Equal(t, "off", RepeatOff.String())
	assert.Equal(t, "unknown", Repeat(9).String())
}
