// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeLookup answers from the favorites it holds. It finds a favorite of every track and of no
// stream. It fails every question while err is set.
type fakeLookup struct {
	// err fails every question when set.
	err error
	// favs holds the favorite keys.
	favs map[favorites.Key]bool
	// streams holds the favorite stations' streams by address. A station that is no favorite
	// holds false.
	streams map[string]bool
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

// Current returns the favorite of a track, and fails for a stream.
//
// Parameters:
//   - _: unused.
//   - item: the item.
//   - kind: what of it to mark.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: for a stream.
func (*fakeLookup) Current(_ context.Context, item *playback.Item, kind favorites.Kind) (favorites.Favorite, error) {
	if item.Source == source.RadioKey {
		return favorites.Favorite{}, errors.New("no station")
	}

	return favorites.FromItem(item, kind)
}

// Streams answers from the streams the fake holds.
//
// Parameters:
//   - _: unused.
//   - urls: the streams' addresses.
//
// Returns:
//   - map[string]bool: the answers for the streams of stations.
//   - error: f.err.
func (f *fakeLookup) Streams(_ context.Context, urls []string) (map[string]bool, error) {
	f.asked++

	if f.err != nil {
		return nil, f.err
	}

	found := map[string]bool{}
	for _, rawURL := range urls {
		if favorite, ok := f.streams[rawURL]; ok {
			found[rawURL] = favorite
		}
	}

	return found, nil
}

// runNow returns a runner whose commands run work under the test's context, as the update loop's
// commands would.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Run: the runner.
func runNow(t *testing.T) Run {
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

	track := media.Track{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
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
	assert.True(t, marks.Is(key), "the answers keep showing after a change")

	lib.favs = nil
	stale := msg
	cmd = marks.Ask(lib, []favorites.Key{key}, runNow(t))
	require.NotNil(t, cmd, "a change asks again")

	marks.Update(stale)
	assert.True(t, marks.Is(key), "an answer from before the change is dropped")

	lib.err = errors.New("boom")
	marks.Update(cmd())
	assert.True(t, marks.Is(key), "a failed answer is dropped")

	lib.err = nil
	cmd = marks.Ask(lib, []favorites.Key{key}, runNow(t))
	require.NotNil(t, cmd, "a failed key is asked again")
	marks.Update(cmd())
	assert.False(t, marks.Is(key))

	assert.False(t, marks.Update("other"), "a message of no question")
}

// TestAskPlaying covers the question about the current item:
//   - a favorite track marks the player.
//   - the item is asked about once a generation.
//   - an answer for another item is dropped.
//   - a stream of no station is no favorite.
//   - nothing current clears the mark.
func TestAskPlaying(t *testing.T) {
	t.Parallel()

	item := playback.Item{Source: source.LocalKey, Ref: "/music/Angel.flac", Title: "Angel"}
	other := playback.Item{Source: source.LocalKey, Ref: "/music/Teardrop.flac", Title: "Teardrop"}
	lib := &fakeLookup{favs: map[favorites.Key]bool{favorites.TrackKey(item.Source, item.Ref): true}}
	marks := New()
	st := playback.State{Queue: []playback.Entry{{Item: item, ID: 1}, {Item: other, ID: 2}}, Current: 1}

	cmd := marks.AskPlaying(lib, &st, runNow(t))
	require.NotNil(t, cmd)
	assert.Nil(t, marks.AskPlaying(lib, &st, runNow(t)), "the item is asked about once")

	st.Current = 2
	stale := cmd()
	next := marks.AskPlaying(lib, &st, runNow(t))
	require.NotNil(t, next)

	marks.Update(stale)
	assert.False(t, marks.PlayingIs(&item), "an answer for another item is dropped")

	marks.Update(next())
	assert.False(t, marks.PlayingIs(&other))

	st.Current = 1
	marks.Update(marks.AskPlaying(lib, &st, runNow(t))())
	assert.True(t, marks.PlayingIs(&item))

	lib.err = errors.New("boom")
	marks.Changed()
	marks.Update(marks.AskPlaying(lib, &st, runNow(t))())
	assert.True(t, marks.PlayingIs(&item), "a failed answer keeps the mark")

	stream := playback.Item{Source: source.RadioKey, Ref: "https://dead.example/air", Title: "Dead Air"}
	st = playback.State{Queue: []playback.Entry{{Item: stream, ID: 1}}, Current: 1}
	marks.Update(marks.AskPlaying(lib, &st, runNow(t))())
	assert.False(t, marks.PlayingIs(&stream), "a stream of no station is no favorite")

	assert.Nil(t, marks.AskPlaying(lib, &playback.State{}, runNow(t)))
	assert.Empty(t, marks.playing.source, "nothing current clears the mark")
}

// TestAskStreams covers the question about the queued streams:
//   - a favorite station's stream is marked.
//   - another station's stream is not.
//   - a stream of no station is left unmarked.
//   - each stream is asked about once a generation.
func TestAskStreams(t *testing.T) {
	t.Parallel()

	lib := &fakeLookup{streams: map[string]bool{"https://groove.example": true, "https://dublab.example": false}}
	marks := New()
	urls := []string{"https://groove.example", "https://dublab.example", "https://dead.example"}

	cmd := marks.AskStreams(lib, urls, runNow(t))
	require.NotNil(t, cmd)
	assert.Nil(t, marks.AskStreams(lib, urls, runNow(t)), "each stream is asked about once")

	marks.Update(cmd())
	assert.True(t, marks.Is(favorites.StreamKey("https://groove.example")))
	assert.False(t, marks.Is(favorites.StreamKey("https://dublab.example")))
	assert.False(t, marks.Is(favorites.StreamKey("https://dead.example")))
}
