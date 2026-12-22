// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// memoryFeeds answers feed requests from memory, without a network, which lets the refresher run in
// a synctest bubble, and records when each feed was asked for.
type memoryFeeds struct {
	// feeds maps a host to its feed.
	feeds map[string]string
	// at lists when each host was asked, after start.
	at map[string][]time.Duration
	// start is when the test began.
	start time.Time
	// mu guards at.
	mu sync.Mutex
}

// keysWatcher passes the reads and the changes of the settings on, recording the keys each
// subscription to the changes follows.
type keysWatcher struct {
	settings.Watcher

	// keys are the keys of each subscription, in order.
	keys [][]string
	// mu guards keys.
	mu sync.Mutex
}

// errNoSetting is what a setting that does not read fails with.
var errNoSetting = errors.New("setting unavailable")

// RoundTrip answers a request for a host's feed.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: always nil.
func (m *memoryFeeds) RoundTrip(req *http.Request) (*http.Response, error) {
	m.mu.Lock()
	m.at[req.URL.Host] = append(m.at[req.URL.Host], time.Since(m.start))
	m.mu.Unlock()

	body, ok := m.feeds[req.URL.Host]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
	}

	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{}, Request: req,
		Body: io.NopCloser(bytes.NewReader([]byte(fmt.Sprintf(body, "https://"+req.URL.Host)))),
	}, nil
}

// times returns when a host was asked.
//
// Parameters:
//   - host: the host's name.
//
// Returns:
//   - []time.Duration: the time of each request since the test began.
func (m *memoryFeeds) times(host string) []time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]time.Duration(nil), m.at[host]...)
}

// Changes records the keys and passes the subscription on.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//   - keys: the settings followed.
//
// Returns:
//   - <-chan struct{}: the settings' channel.
func (w *keysWatcher) Changes(ctx context.Context, keys ...string) <-chan struct{} {
	w.mu.Lock()
	w.keys = append(w.keys, keys)
	w.mu.Unlock()

	return w.Watcher.Changes(ctx, keys...)
}

// followed returns the keys of each subscription.
//
// Returns:
//   - [][]string: the keys, in order.
func (w *keysWatcher) followed() [][]string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.keys)
}

// TestImport covers adding the feeds of a subscription list:
//   - new feeds are added.
//   - one added already is skipped.
//   - one that fails is counted with its name, without stopping the others.
//   - a private one is added as a private feed, its address in the secrets store.
func TestImport(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	first := newFeedServer(t, rssWith("First", "A=a"))
	lib, _ := addFeed(t, db, first)
	creds := useMemory(lib)

	second := newFeedServer(t, rssWith("Second", "B=b"))
	members := newFeedServer(t, rssWith("Private", "D=d"))
	broken := newFeedServer(t, rssWith("Broken", "C=c"))
	broken.fail(http.StatusGone)

	tally, err := lib.Import(t.Context(), []feed.Outline{
		{Title: "First", URL: first.URL()},
		{Title: "Second", URL: second.URL()},
		{Title: "Private", URL: members.URL() + "?token=" + testToken},
		{Title: "", URL: broken.URL() + "?token=" + testToken},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, tally.Added)
	assert.Equal(t, 1, tally.Skipped)
	require.Len(t, tally.Failed, 1)
	require.ErrorIs(t, tally.Failed[0], feed.ErrFeedRefused)
	assert.NotContains(t, tally.Failed[0].Error(), testToken, "the failure names the feed without its token")

	all, err := List(t.Context(), db)
	require.NoError(t, err)
	require.Len(t, all, 3)

	kept, err := Find(t.Context(), db, "Private")
	require.NoError(t, err)
	assert.True(t, kept.Private)
	assert.NotContains(t, kept.FeedURL, testToken)
	assert.Equal(t, members.URL()+"?token="+testToken, creds.Items()[private.FeedItem(kept.ID)].Reveal())
}

// TestRunRefresher covers the refresher:
//   - a podcast last refreshed longer ago than the interval refreshes at once.
//   - it refreshes again each interval after.
//   - a change of the setting takes effect at once.
//   - a podcast whose feed fails is tried again an interval later rather than at once.
//   - the refresher follows the changes of its setting alone, so another setting's change never
//     wakes it.
func TestRunRefresher(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
		require.NoError(t, err)

		defer func() { _ = db.Close() }()

		feeds := &memoryFeeds{
			feeds: map[string]string{"good.example": rssWith("Good", "A=a")}, at: map[string][]time.Duration{},
			start: time.Now(), mu: sync.Mutex{},
		}
		lib := NewLibrary(db, &http.Client{Transport: feeds})

		_, err = lib.Add(t.Context(), "https://good.example/feed.xml")
		require.NoError(t, err)

		// The broken feed was added once and has gone since.
		feeds.feeds["broken.example"] = rssWith("Broken", "B=b")

		_, err = lib.Add(t.Context(), "https://broken.example/feed.xml")
		require.NoError(t, err)
		delete(feeds.feeds, "broken.example")

		// Both were refreshed long ago, such as before gofi started.
		require.NoError(t, setRefreshed(t, db, time.Now().Add(-48*time.Hour)))

		stored := settings.New(db, settings.Builtin())
		_, err = stored.Set(t.Context(), settings.PodcastRefresh.Name(), []string{"2"})
		require.NoError(t, err)

		cfg := &keysWatcher{Watcher: stored, keys: nil, mu: sync.Mutex{}}
		log := zerolog.Nop()

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})

		go func() {
			RunRefresher(ctx, lib, cfg, &log)
			close(done)
		}()

		time.Sleep(5 * time.Hour)
		synctest.Wait()

		_, err = stored.Set(t.Context(), settings.PodcastRefresh.Name(), []string{"1"})
		require.NoError(t, err)
		time.Sleep(90 * time.Minute)
		synctest.Wait()

		cancel()
		<-done

		hour := time.Hour

		assert.Equal(t, []time.Duration{0, 0, 2 * hour, 4 * hour, 5 * hour, 6 * hour}, feeds.times("good.example"),
			"added, at once, every 2 hours, then every hour once the setting changes")
		assert.Equal(t, []time.Duration{0, 0, 2 * hour, 4 * hour, 5 * hour, 6 * hour}, feeds.times("broken.example"),
			"a failed feed waits the interval too")
		assert.Equal(t, [][]string{{settings.PodcastRefresh.Name()}}, cfg.followed())
	})
}

// TestRefreshInterval covers a refresh interval that does not read, or is under an hour, which
// falls back to the default.
func TestRefreshInterval(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	assert.Equal(t, defaultRefreshHours*time.Hour, refreshInterval(t.Context(),
		settings.Reading[int]{Err: errNoSetting, Value: 0, Default: false}, &log))
	assert.Equal(t, defaultRefreshHours*time.Hour, refreshInterval(t.Context(),
		settings.Reading[int]{Err: nil, Value: 0, Default: false}, &log))
	assert.Equal(t, 3*time.Hour, refreshInterval(t.Context(),
		settings.Reading[int]{Err: nil, Value: 3, Default: false}, &log))
}

// setRefreshed sets when every podcast was last refreshed.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - at: the time.
//
// Returns:
//   - error: the write failure.
func setRefreshed(t *testing.T, db *store.Store, at time.Time) error {
	t.Helper()

	return updateEpisode(t.Context(), db, `UPDATE podcasts SET refreshed = ?`, at.Unix())
}
