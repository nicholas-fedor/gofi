// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// fakeLookup answers from the favorites it holds. It finds a favorite of every track and of no
// stream. It fails every question while err is set.
type fakeLookup struct {
	// err fails every question when set.
	err error
	// favs holds the favorite keys.
	favs map[favorites.Key]bool
	// asked counts the questions.
	asked int
}

// The fake answers the marks.
var _ Lookup = (*fakeLookup)(nil)

// Is answers from the favorites the fake holds.
//
// Parameters:
//   - _: unused.
//   - keys: the keys.
//
// Returns:
//   - map[favorites.Key]bool: the favorites among keys.
//   - error: f.err.
func (f *fakeLookup) Is(_ context.Context, keys []favorites.Key) (map[favorites.Key]bool, error) {
	f.asked++

	if f.err != nil {
		return nil, f.err
	}

	found := map[favorites.Key]bool{}
	for _, key := range keys {
		if f.favs[key] {
			found[key] = true
		}
	}

	return found, nil
}

// CurrentIs reports whether a track is a favorite the fake holds. A stream is no station's, so
// it is none.
//
// Parameters:
//   - ctx: bounds the question.
//   - item: the item.
//
// Returns:
//   - bool: whether it is a favorite.
//   - error: f.err.
func (f *fakeLookup) CurrentIs(ctx context.Context, item *queue.Item) (bool, error) {
	if item.Source == source.RadioKey {
		return false, nil
	}

	key := favorites.TrackKey(item.Source, item.Ref)
	found, err := f.Is(ctx, []favorites.Key{key})

	return found[key], err
}

// runNow returns a runner whose commands run work under the test's context, as the update loop's
// commands would.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - ask.Run: the runner.
func runNow(t *testing.T) ask.Run {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// TestAsk covers the questions about the views' keys:
//   - each key is asked about once a generation.
//   - an answer of an older generation or one that failed is dropped.
//   - the keys of a failed answer are asked again.
//   - a change to the favorites asks every key again while the answers so far keep showing.
func TestAsk(t *testing.T) {
	t.Parallel()

	track := catalog.Track{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	key := favorites.TrackKey(track.Source, track.Ref)
	lib := &fakeLookup{favs: map[favorites.Key]bool{key: true}}
	marks := New()

	cmd := marks.Ask(lib, []favorites.Key{key, key}, runNow(t))
	require.NotNil(t, cmd)
	assert.Nil(t, marks.Ask(lib, []favorites.Key{key}, runNow(t)), "a key is asked about once a generation")

	msg := cmd()
	assert.True(t, marks.Update(msg))
	assert.True(t, marks.Track(&track))

	marks.Changed()
	assert.True(t, marks.is(key), "the answers keep showing after a change")

	lib.favs = nil
	stale := msg
	cmd = marks.Ask(lib, []favorites.Key{key}, runNow(t))
	require.NotNil(t, cmd, "a change asks again")

	marks.Update(stale)
	assert.True(t, marks.is(key), "an answer from before the change is dropped")

	lib.err = errors.New("boom")
	marks.Update(cmd())
	assert.True(t, marks.is(key), "a failed answer is dropped")

	lib.err = nil
	cmd = marks.Ask(lib, []favorites.Key{key}, runNow(t))
	require.NotNil(t, cmd, "a failed key is asked again")
	marks.Update(cmd())
	assert.False(t, marks.is(key))

	assert.False(t, marks.Update("other"), "a message of no question")
}

// TestAskForgets covers the marks staying small: once they hold more than 4,096 keys, they forget
// every key but the ones the views show now, and keep those keys' answers.
func TestAskForgets(t *testing.T) {
	t.Parallel()

	shown := favorites.TrackKey(source.LocalKey, "/music/shown.flac")
	lib := &fakeLookup{favs: map[favorites.Key]bool{shown: true}}
	marks := New()

	marks.Update(marks.Ask(lib, []favorites.Key{shown}, runNow(t))())
	require.True(t, marks.is(shown))

	passed := make([]favorites.Key, 0, keptKeys)
	for i := range keptKeys {
		passed = append(passed, favorites.TrackKey(source.LocalKey, fmt.Sprintf("/music/%d.flac", i)))
	}

	marks.Update(marks.Ask(lib, passed, runNow(t))())
	assert.Len(t, marks.asked, keptKeys, "the keys the views show now, without the one shown before")

	assert.Nil(t, marks.Ask(lib, passed[:10], runNow(t)), "the kept keys are not asked about again")

	marks.Update(marks.Ask(lib, append([]favorites.Key{shown}, passed...), runNow(t))())
	assert.True(t, marks.is(shown), "a forgotten key is asked about again once it shows")
}

// TestAskPlaying covers the question about the current item:
//   - a favorite track marks the player.
//   - the item is asked about once a generation.
//   - an answer for another item is dropped.
//   - a stream of no station is no favorite.
//   - nothing current clears the mark.
func TestAskPlaying(t *testing.T) {
	t.Parallel()

	item := queue.Item{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	other := queue.Item{Source: source.LocalKey, Ref: "/music/Teardrop.flac", Title: "Teardrop"}
	lib := &fakeLookup{favs: map[favorites.Key]bool{favorites.TrackKey(item.Source, item.Ref): true}}
	marks := New()
	st := playback.State{Queue: []queue.Entry{{Item: item, ID: 1}, {Item: other, ID: 2}}, Current: 1}

	cmd := marks.AskPlaying(lib, &st, runNow(t))
	require.NotNil(t, cmd)
	assert.Nil(t, marks.AskPlaying(lib, &st, runNow(t)), "the item is asked about once")

	st.Current = 2
	stale := cmd()
	next := marks.AskPlaying(lib, &st, runNow(t))
	require.NotNil(t, next)

	marks.Update(stale)
	assert.False(t, marks.playingIs(&item), "an answer for another item is dropped")

	marks.Update(next())
	assert.False(t, marks.playingIs(&other))

	st.Current = 1
	marks.Update(marks.AskPlaying(lib, &st, runNow(t))())
	assert.True(t, marks.playingIs(&item))

	lib.err = errors.New("boom")
	marks.Changed()
	marks.Update(marks.AskPlaying(lib, &st, runNow(t))())
	assert.True(t, marks.playingIs(&item), "a failed answer keeps the mark")

	stream := queue.Item{Source: source.RadioKey, Ref: "https://dead.example/air", Title: "Dead Air"}
	st = playback.State{Queue: []queue.Entry{{Item: stream, ID: 1}}, Current: 1}
	marks.Update(marks.AskPlaying(lib, &st, runNow(t))())
	assert.False(t, marks.playingIs(&stream), "a stream of no station is no favorite")

	assert.Nil(t, marks.AskPlaying(lib, &playback.State{}, runNow(t)))
	assert.Empty(t, marks.playing.source, "nothing current clears the mark")
}
