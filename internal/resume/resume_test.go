// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"math/rand/v2"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// player runs a controller on the audio fixtures with a fake device.
type player struct {
	ctrl *playback.Controller
	sink *audiotest.Sink
}

func newPlayer(t *testing.T) *player {
	t.Helper()

	engine := audio.NewEngine(audio.DefaultSampleRate)
	sink := audiotest.NewSink(engine, audio.DefaultSampleRate, 4096)

	registry := sources.NewRegistry()
	registry.Register(local.Name, &local.Source{})

	ctrl := playback.New(sink, engine, registry, playback.Options{
		Rand: rand.New(rand.NewPCG(3, 4)),
		Tick: time.Hour,
	})

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, ctrl.Run(ctx)) })
	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	return &player{ctrl: ctrl, sink: sink}
}

func fixtures(t *testing.T, names ...string) []playback.Item {
	t.Helper()

	items := make([]playback.Item, 0, len(names))

	for _, name := range names {
		path, err := filepath.Abs(filepath.Join("..", "audio", "testdata", name))
		require.NoError(t, err)

		items = append(items, local.Item(path))
	}

	return items
}

func refs(st *playback.State) []string {
	out := make([]string, 0, len(st.Queue))
	for _, e := range st.Queue {
		out = append(out, filepath.Base(e.Item.Ref))
	}

	return out
}

func current(st *playback.State) string {
	if i := st.Index(); i >= 0 {
		return filepath.Base(st.Queue[i].Item.Ref)
	}

	return ""
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	saved := playback.Saved{
		Items: []playback.Item{
			{
				Source:   "local",
				Ref:      "/music/a.flac",
				Title:    "a",
				Artist:   "Air",
				Album:    "Moon Safari",
				Year:     1998,
				Duration: 5*time.Minute + 7*time.Second,
			},
			{Source: "local", Ref: "/music/\xff\xfe-not-utf8.flac", Title: "b"},
			{Source: "radio", Ref: "station-7", Title: "c"},
		},
		Order:    []int{2, 0, 1},
		Current:  1,
		Position: 83 * time.Second,
		Volume:   0.4,
		Repeat:   playback.RepeatAll,
		Shuffle:  true,
	}

	require.NoError(t, Save(t.Context(), db, &saved))

	loaded, err := Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)

	saved.Items, saved.Order, saved.Current = saved.Items[:1], []int{0}, 0
	require.NoError(t, Save(t.Context(), db, &saved), "saving again replaces the queue")

	loaded, err = Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, saved, loaded)
}

func TestLoadEmpty(t *testing.T) {
	t.Parallel()

	loaded, err := Load(t.Context(), openStore(t))
	require.NoError(t, err)
	assert.Equal(t, playback.Saved{Current: -1, Volume: 1, Order: []int{}}, loaded)
}

func TestRestoreContinuesWhereSaved(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	items := fixtures(t, "s16-44k-stereo.flac", "vorbis-44k.ogg", "s16-44k.wav", "vbr-art.mp3")

	first := newPlayer(t)
	require.NoError(t, first.ctrl.Play(ctx, items, 1))
	require.NoError(t, first.ctrl.SetShuffle(ctx, true))
	require.NoError(t, first.ctrl.SetRepeat(ctx, playback.RepeatOne))
	require.NoError(t, first.ctrl.SetVolume(ctx, 0.3))
	require.NoError(t, first.ctrl.Seek(ctx, 200*time.Millisecond))

	before, err := first.ctrl.State(ctx)
	require.NoError(t, err)

	saved := before.Saved()
	require.NoError(t, Save(ctx, db, &saved))

	loaded, err := Load(ctx, db)
	require.NoError(t, err)

	second := newPlayer(t)
	require.NoError(t, second.ctrl.Restore(ctx, &loaded))

	after, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, refs(&before), refs(&after), "the shuffled play order survives")
	assert.Equal(t, current(&before), current(&after))
	assert.Equal(t, 200*time.Millisecond, after.Position)
	assert.Equal(t, playback.StatusStopped, after.Status, "a restored queue waits for resume")
	assert.True(t, after.Shuffle)
	assert.Equal(t, playback.RepeatOne, after.Repeat)
	assert.InDelta(t, 0.3, second.sink.Volume(), 0)

	require.NoError(t, second.ctrl.Resume(ctx))

	resumed, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, playback.StatusPlaying, resumed.Status)
	assert.Equal(t, current(&before), current(&resumed))
	assert.Equal(t, 200*time.Millisecond, resumed.Position, "playback continues at the saved spot")

	require.NoError(t, second.ctrl.SetShuffle(ctx, false))

	unshuffled, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"s16-44k-stereo.flac", "vorbis-44k.ogg", "s16-44k.wav", "vbr-art.mp3",
	}, refs(&unshuffled), "turning shuffle off returns to the added order")
}

func TestRestoreRejectsBadOrder(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	p := newPlayer(t)
	saved := playback.Saved{
		Items:   fixtures(t, "s16-44k.wav", "vorbis-44k.ogg"),
		Order:   []int{1, 1},
		Current: 5,
		Volume:  2,
	}

	require.NoError(t, p.ctrl.Restore(ctx, &saved))

	st, err := p.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(
		t,
		[]string{"s16-44k.wav", "vorbis-44k.ogg"},
		refs(&st),
		"falls back to added order",
	)
	assert.Empty(t, current(&st), "an out-of-range current entry is dropped")
	assert.InDelta(t, 1.0, st.Volume, 0, "volume is clamped")
}

func TestRunSavesOnExit(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- Run(ctx, p.ctrl, db, time.Hour) }()

	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")
	require.NoError(t, p.ctrl.Play(t.Context(), items, 1))
	require.NoError(t, p.ctrl.Pause(t.Context()))

	cancel()
	require.NoError(t, <-done)

	loaded, err := Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, items, loaded.Items)
	assert.Equal(t, 1, loaded.Current)
}
