// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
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

// fakeOpener opens synthetic tracks by ref and counts opens and closes.
type fakeOpener struct {
	frames map[string]int
	// lengthless names refs whose decoded stream reports no length.
	lengthless map[string]bool
	// remote names refs that stream from a server, so they cannot seek in place.
	remote map[string]bool
	// asked counts the opens asked for by ref, those that failed included.
	asked  map[string]int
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

// Stream fills samples with the next frames and reports false once the track is exhausted.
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
func (s *seqStream) Err() error { return nil }

// Len returns the track length in frames.
func (s *seqStream) Len() int { return s.frames }

// Position returns the current read position in frames.
func (s *seqStream) Position() int { return s.pos }

// Seek moves the read position to frame p.
func (s *seqStream) Seek(p int) error {
	s.pos = p

	return nil
}

// Close counts the close on the opener that produced the stream.
func (s *seqStream) Close() error {
	s.opener.mu.Lock()
	defer s.opener.mu.Unlock()

	s.opener.closed++

	return nil
}

// Open returns a seekable seqStream for the item's ref, or errMissing for an unknown ref.
func (f *fakeOpener) Open(_ context.Context, item *Item) (*audio.Decoded, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.asked == nil {
		f.asked = map[string]int{}
	}

	f.asked[item.Ref]++

	frames, ok := f.frames[item.Ref]
	if !ok {
		return nil, errMissing
	}

	f.opened++

	// A lengthless ref plays its frames but reports no length, like a remote MP3 stream.
	length := frames
	if f.lengthless[item.Ref] {
		length = 0
	}

	return &audio.Decoded{
		Stream:   &seqStream{opener: f, frames: frames},
		Format:   beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2},
		Codec:    audio.CodecFLAC,
		Frames:   length,
		Seekable: length > 0 && !f.remote[item.Ref],
	}, nil
}

// tries returns how many opens of ref were asked for, those that failed included.
func (f *fakeOpener) tries(ref string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.asked[ref]
}

// counts returns how many tracks were opened and closed.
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

// newHarness starts a controller on a fake sink and an opener serving the given track lengths in
// frames. On cleanup it stops the controller and checks that every opened track was closed.
func newHarness(t *testing.T, frames map[string]int) *harness {
	t.Helper()

	opener := &fakeOpener{frames: frames}

	return newHarnessFor(t, opener, opener)
}

// newHarnessFor starts a controller on a fake sink that opens items through opener, which wraps
// fake, and checks on cleanup that every track fake opened was closed.
func newHarnessFor(t *testing.T, opener Opener, fake *fakeOpener) *harness {
	t.Helper()

	engine := audio.NewEngine(testRate)
	sink := audiotest.NewSink(engine, testRate, testAhead)
	ctrl := New(sink, engine, opener, Options{Rand: rand.New(rand.NewPCG(1, 2)), Tick: time.Hour})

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

// queuedNext returns the ID of the entry the engine has opened to follow the decoding one,
// even when that entry has left the queue, or 0 when none. Unlike settle, it reads the engine
// as the last command left it, without syncing the next track first.
func (h *harness) queuedNext(t *testing.T) uint64 {
	t.Helper()

	var id uint64

	err := h.c.view(t.Context(), func(context.Context) error {
		if _, next := h.c.engine.Tracks(); next != nil {
			id = h.c.loaded[next]
		}

		return nil
	})
	require.NoError(t, err)

	return id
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

// items returns queue items from the test source for the given refs.
func items(refs ...string) []Item {
	out := make([]Item, 0, len(refs))
	for _, ref := range refs {
		out = append(out, Item{Source: "test", Ref: ref, Title: ref})
	}

	return out
}

// uniform returns track lengths for fakeOpener that give every ref the same number of frames.
func uniform(frames int, refs ...string) map[string]int {
	out := make(map[string]int, len(refs))
	for _, ref := range refs {
		out[ref] = frames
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

// entryIDs returns the IDs of the queue entries in play order.
func entryIDs(st *State) []uint64 {
	out := make([]uint64, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, e.ID)
	}

	return out
}

// refs returns the refs of the queue entries in play order.
func refs(st *State) []string {
	out := make([]string, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, e.Item.Ref)
	}

	return out
}

// waitState settles the controller until its state passes check, and fails the test when it
// does not within [eventually].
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
