// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package progress

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// fakeSubscriber hands out a channel of snapshots the test sends.
type fakeSubscriber struct {
	// states carries the snapshots.
	states chan playback.State
	// err fails the subscription when set.
	err error
}

// showFeed is a podcast's feed with one episode, in which the %[1]s verb becomes the host's
// address.
const showFeed = `<?xml version="1.0"?><rss version="2.0"><channel><title>Show</title>` +
	`<item><title>One</title><guid>g1</guid><pubDate>Fri, 20 Oct 2026 07:00:00 GMT</pubDate>` +
	`<enclosure url="%[1]s/audio/g1.mp3" type="audio/mpeg"/></item></channel></rss>`

// errNoController is what a subscription to a controller that stopped fails with.
var errNoController = errors.New("controller stopped")

// Subscribe returns the snapshots.
//
// Returns:
//   - <-chan playback.State: the snapshots.
//   - error: the failure set.
func (f *fakeSubscriber) Subscribe(context.Context) (<-chan playback.State, error) {
	if f.err != nil {
		return nil, f.err
	}

	return f.states, nil
}

// snapshot returns a snapshot whose current entry plays item.
//
// Parameters:
//   - entry: the entry's ID.
//   - item: the item.
//   - position: the position.
//   - duration: the length the stream gives, or 0.
//   - status: the transport status.
//
// Returns:
//   - playback.State: the snapshot.
func snapshot(
	entry uint64, item queue.Item, position, duration time.Duration, status playback.Status,
) playback.State {
	return playback.State{
		Queue: []queue.Entry{{Item: item, ID: entry}}, Current: entry, Position: position, Duration: duration,
		Status: status,
	}
}

// oneEpisode adds a podcast with one episode and returns its item.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - queue.Item: the episode's item.
//   - int64: the episode's ID.
func oneEpisode(t *testing.T, db *store.Store) (queue.Item, int64) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, showFeed, "http://"+r.Host)
	}))
	t.Cleanup(server.Close)

	podcast, err := podcasts.NewLibrary(db, httpx.NewClient()).Add(t.Context(), server.URL+"/feed.xml")
	require.NoError(t, err)

	episodes, err := podcasts.Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	return ipctest.Played(t, db, podcast.Title, "1"), episodes[0].ID
}

// newStore opens a database in a temporary directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func newStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// episodeAt reads an episode's progress.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - id: the episode's ID.
//
// Returns:
//   - podcasts.Episode: the episode.
func episodeAt(t *testing.T, db *store.Store, id int64) podcasts.Episode {
	t.Helper()

	episode, err := podcasts.EpisodeByID(t.Context(), db, id)
	require.NoError(t, err)

	return episode
}

// newProgress returns a follower that saves on every move, for driving it a snapshot at a time.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - *progress: the follower.
func newProgress(db *store.Store) *progress {
	log := zerolog.Nop()

	return &progress{db: db, log: &log, saved: -1, interval: 0}
}

// TestProgressSaves covers following an episode as it plays:
//   - each move of a second or more is saved, and a smaller one is not.
//   - a pause saves at once.
//   - a stop keeps the position heard before it even though it resets the position.
func TestProgressSaves(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	item, id := oneEpisode(t, db)
	follow := newProgress(db)

	follow.observe(ctx, new(snapshot(1, item, 5*time.Second, time.Hour, playback.StatusPlaying)))
	assert.Equal(t, 5*time.Second, episodeAt(t, db, id).Position)

	follow.observe(ctx, new(snapshot(1, item, 5500*time.Millisecond, time.Hour, playback.StatusPlaying)))
	assert.Equal(t, 5*time.Second, episodeAt(t, db, id).Position, "a move under a second is not saved")

	follow.interval = time.Hour

	follow.observe(ctx, new(snapshot(1, item, 40*time.Second, time.Hour, playback.StatusPlaying)))
	assert.Equal(t, 5*time.Second, episodeAt(t, db, id).Position, "the interval holds saves back while it plays")

	follow.observe(ctx, new(snapshot(1, item, 41*time.Second, time.Hour, playback.StatusPaused)))
	assert.Equal(t, 41*time.Second, episodeAt(t, db, id).Position, "a pause saves at once")

	follow.observe(ctx, new(snapshot(1, item, 50*time.Second, time.Hour, playback.StatusPlaying)))
	follow.observe(ctx, new(snapshot(1, item, 0, time.Hour, playback.StatusStopped)))
	assert.Equal(t, 50*time.Second, episodeAt(t, db, id).Position, "a stop keeps the position heard before it")
	assert.Zero(t, follow.episode)
}

// TestProgressWhileOpening covers an episode that is slow to open and is paused before it opens.
// The follower saves over where it stopped only once it opens and plays.
func TestProgressWhileOpening(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	item, id := oneEpisode(t, db)
	require.NoError(t, podcasts.SetPosition(ctx, db, id, time.Minute))

	follow := newProgress(db)

	opening := snapshot(1, item, 0, 0, playback.StatusPaused)
	opening.Loading = true

	follow.observe(ctx, &opening)
	assert.Equal(t, time.Minute, episodeAt(t, db, id).Position, "an episode that opens saves nothing")
	assert.Zero(t, follow.episode)

	follow.observe(ctx, new(snapshot(1, item, 61*time.Second, time.Hour, playback.StatusPlaying)))
	assert.Equal(t, 61*time.Second, episodeAt(t, db, id).Position, "the episode is followed once it opens")
}

// TestProgressFinishes covers an episode heard to near its end. It is marked finished and starts
// over, by the length the stream gives or else the item's. A short episode's margin is a tenth of
// it.
func TestProgressFinishes(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	item, id := oneEpisode(t, db)
	follow := newProgress(db)

	follow.observe(ctx, new(snapshot(1, item, 10*time.Minute, time.Hour, playback.StatusPlaying)))
	follow.observe(ctx, new(snapshot(1, item, 59*time.Minute+31*time.Second, time.Hour, playback.StatusPlaying)))

	episode := episodeAt(t, db, id)
	assert.True(t, episode.Finished)
	assert.Zero(t, episode.Position)

	// Playing it again from the start makes it unfinished.
	item.Duration = 100 * time.Second
	follow.observe(ctx, new(snapshot(2, item, 20*time.Second, 0, playback.StatusPaused)))
	assert.False(t, episodeAt(t, db, id).Finished)

	follow.observe(ctx, new(snapshot(2, item, 91*time.Second, 0, playback.StatusPlaying)))
	assert.True(t, episodeAt(t, db, id).Finished, "within a tenth of the item's length")
}

// TestProgressLeaves covers playback moving on. Leaving an episode saves where it was, while
// another source's item and an item whose ref is no episode's are left alone.
func TestProgressLeaves(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	item, id := oneEpisode(t, db)
	follow := newProgress(db)
	follow.interval = time.Hour

	follow.observe(ctx, new(snapshot(1, item, 3*time.Minute, time.Hour, playback.StatusPlaying)))
	follow.saved = 3 * time.Minute
	follow.observe(ctx, new(snapshot(1, item, 4*time.Minute, time.Hour, playback.StatusPlaying)))

	song := queue.Item{Source: "local", Ref: "/music/a.flac", Title: "Angel"}
	follow.observe(ctx, new(snapshot(2, song, time.Second, time.Minute, playback.StatusPlaying)))
	assert.Equal(t, 4*time.Minute, episodeAt(t, db, id).Position)
	assert.Zero(t, follow.episode)

	bad := item
	bad.Ref = "not an id"
	follow.observe(ctx, new(snapshot(3, bad, time.Second, time.Minute, playback.StatusPlaying)))
	assert.Zero(t, follow.episode)

	follow.observe(ctx, &playback.State{})
	assert.Zero(t, follow.episode)
}

// TestProgressRanOut covers an episode whose length nobody gives. Once the queue runs out after it,
// it played to its end and is marked finished. Removing it from the queue saves where it was, and
// so does a failure that stopped it.
func TestProgressRanOut(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	item, id := oneEpisode(t, db)
	item.Duration = 0

	for _, tt := range []struct {
		// name names the case.
		name string
		// end is the snapshot after the episode.
		end playback.State
		// finished reports whether the episode counts as played to its end.
		finished bool
	}{
		{name: "ran out", end: playback.State{
			Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 0, Status: playback.StatusStopped,
		}, finished: true},
		{name: "removed", end: playback.State{Queue: nil, Current: 0, Status: playback.StatusStopped}, finished: false},
		{name: "failed", end: playback.State{
			Err: errNoController, Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 0, Status: playback.StatusStopped,
		}, finished: false},
	} {
		follow := newProgress(db)

		follow.observe(ctx, new(snapshot(1, item, 50*time.Second, 0, playback.StatusPlaying)))
		follow.observe(ctx, &tt.end)

		episode := episodeAt(t, db, id)
		assert.Equal(t, tt.finished, episode.Finished, tt.name)
		assert.Zero(t, follow.episode, tt.name)

		if !tt.finished {
			assert.Equal(t, 50*time.Second, episode.Position, tt.name)
		}

		require.NoError(t, podcasts.SetPosition(ctx, db, id, 0))
	}
}

// TestFollowProgress covers the follower on a subscription, whose last position is saved once the
// subscription closes. A subscription that fails ends it at once.
func TestFollowProgress(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	item, id := oneEpisode(t, db)
	log := zerolog.Nop()

	sub := &fakeSubscriber{states: make(chan playback.State), err: nil}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		Follow(ctx, sub, db, &log)
		close(done)
	}()

	sub.states <- snapshot(1, item, 0, time.Hour, playback.StatusPlaying)
	sub.states <- snapshot(1, item, 7*time.Minute, time.Hour, playback.StatusPlaying)

	cancel()
	close(sub.states)
	<-done

	assert.Equal(t, 7*time.Minute, episodeAt(t, db, id).Position, "the last position is saved on the way out")

	Follow(t.Context(), &fakeSubscriber{states: nil, err: errNoController}, db, &log)
}
