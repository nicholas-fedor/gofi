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
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// memoryFeeds answers feed requests from memory, without a network, so the refresher runs in a
// synctest bubble. It records when each feed was asked for.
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

// fakeSettings holds the refresh interval and signals its changes.
type fakeSettings struct {
	// changes signals a change.
	changes chan struct{}
	// err fails the reads when set.
	err error
	// hours is podcasts.refresh_hours.
	hours int
	// mu guards hours and err.
	mu sync.Mutex
}

// errNoSetting is what a setting that does not read fails with.
var errNoSetting = errors.New("setting unavailable")

// RoundTrip answers a request for a host's feed.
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
func (m *memoryFeeds) times(host string) []time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]time.Duration(nil), m.at[host]...)
}

// Int returns the refresh interval.
func (s *fakeSettings) Int(context.Context, string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.hours, s.err
}

// Changes returns the change signal.
func (s *fakeSettings) Changes(context.Context, ...string) <-chan struct{} {
	return s.changes
}

// set changes the interval and signals it.
func (s *fakeSettings) set(hours int) {
	s.mu.Lock()
	s.hours = hours
	s.mu.Unlock()

	s.changes <- struct{}{}
}

// TestImport covers adding the feeds of a subscription list: new feeds are added, one added
// already is skipped, one that fails is counted with its name without stopping the others, and
// a private one is added as a private feed, its address in the secrets store.
func TestImport(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	first := newFeedServer(t, rssWith("First", "A=a"))
	lib, _ := addFeed(t, db, first)
	creds := useMemory(lib)

	second := newFeedServer(t, rssWith("Second", "B=b"))
	private := newFeedServer(t, rssWith("Private", "D=d"))
	broken := newFeedServer(t, rssWith("Broken", "C=c"))
	broken.fail(http.StatusGone)

	tally := lib.Import(t.Context(), []feed.Outline{
		{Title: "First", URL: first.URL()},
		{Title: "Second", URL: second.URL()},
		{Title: "Private", URL: private.URL() + "?token=" + testToken},
		{Title: "", URL: broken.URL() + "?token=" + testToken},
	})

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
	assert.Equal(t, private.URL()+"?token="+testToken, creds.Items()[FeedItem(kept.ID)].Reveal())
}

// TestRunRefresher covers the refresher: a podcast last refreshed longer ago than the interval
// refreshes at once, it refreshes again each interval after, a change of the setting takes
// effect at once, and a podcast whose feed fails is tried again an interval later rather than
// at once.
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

		// Both were refreshed long ago, as before gofi started.
		require.NoError(t, setRefreshed(t, db, time.Now().Add(-48*time.Hour)))

		cfg := &fakeSettings{changes: make(chan struct{}), err: nil, hours: 2, mu: sync.Mutex{}}
		log := zerolog.Nop()

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})

		go func() {
			RunRefresher(ctx, lib, cfg, &log)
			close(done)
		}()

		time.Sleep(5 * time.Hour)
		synctest.Wait()

		cfg.set(1)
		time.Sleep(90 * time.Minute)
		synctest.Wait()

		cancel()
		<-done

		hour := time.Hour

		assert.Equal(t, []time.Duration{0, 0, 2 * hour, 4 * hour, 5 * hour, 6 * hour}, feeds.times("good.example"),
			"added, at once, every 2 hours, then every hour once the setting changes")
		assert.Equal(t, []time.Duration{0, 0, 2 * hour, 4 * hour, 5 * hour, 6 * hour}, feeds.times("broken.example"),
			"a failed feed waits the interval too")
	})
}

// TestRefreshInterval covers a refresh interval that does not read, which falls back to the
// default.
func TestRefreshInterval(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	cfg := &fakeSettings{changes: nil, err: errNoSetting, hours: 0, mu: sync.Mutex{}}

	assert.Equal(t, defaultRefreshHours*time.Hour, refreshInterval(t.Context(), cfg, &log))

	cfg.err = nil
	cfg.hours = 3
	assert.Equal(t, 3*time.Hour, refreshInterval(t.Context(), cfg, &log))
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
