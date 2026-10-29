// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testClock is a clock a test moves by hand.
type testClock struct {
	// at is the time it reads.
	at time.Time
	// mu guards at, which the source reads from its open's goroutines.
	mu sync.Mutex
}

// testEpoch is when the tests' clocks start.
var testEpoch = time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)

// now reads the clock.
//
// Returns:
//   - [time.Time]: the time.
func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.at
}

// advance moves the clock on.
//
// Parameters:
//   - by: how far.
func (c *testClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.at = c.at.Add(by)
}

// newTestClock returns a clock at noon UTC on 16 October 2026, when the tests' clocks start.
//
// Returns:
//   - *testClock: the clock.
func newTestClock() *testClock {
	return &testClock{at: testEpoch, mu: sync.Mutex{}}
}

// signedURL returns a media URL that expires at a time.
//
// Parameters:
//   - expires: when it expires.
//
// Returns:
//   - string: the URL.
func signedURL(expires time.Time) string {
	return "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=" + strconv.FormatInt(expires.Unix(), 10) +
		"&sig=1"
}

// TestURLExpiry covers reading when a signed URL expires, and the URLs that do not say.
func TestURLExpiry(t *testing.T) {
	t.Parallel()

	// tests are URLs and the expiry they say, if any.
	tests := []struct {
		name string
		raw  string
		want time.Time
		ok   bool
	}{
		{name: "signed", raw: signedURL(testEpoch), want: time.Unix(testEpoch.Unix(), 0), ok: true},
		{name: "empty", raw: "", want: time.Time{}, ok: false},
		{name: "no expire", raw: "https://example.com/a?sig=1", want: time.Time{}, ok: false},
		{name: "not a number", raw: "https://example.com/a?expire=soon", want: time.Time{}, ok: false},
		{name: "bad URL", raw: "://", want: time.Time{}, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := urlExpiry(tt.raw)
			assert.Equal(t, tt.ok, ok)
			assert.True(t, tt.want.Equal(got), "%v", got)
		})
	}
}

// TestResolveCacheFresh covers hits until a margin before the URL expires, and the formats the
// cache never keeps: one whose URL says nothing of its expiry, and one already inside the
// margin.
func TestResolveCacheFresh(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	cache := newResolveCache(clock.now)
	file := &resolvedAudio{url: signedURL(testEpoch.Add(time.Hour))}

	cache.keep("a", file)

	got, ok := cache.fresh("a")
	require.True(t, ok)
	assert.Same(t, file, got)

	clock.advance(time.Hour - freshMargin)

	_, ok = cache.fresh("a")
	assert.False(t, ok, "an entry stops inside the margin")

	cache.keep("b", &resolvedAudio{url: "https://example.com/a?sig=1"})
	cache.keep("c", &resolvedAudio{url: signedURL(clock.now().Add(freshMargin / 2))})

	for _, ref := range []string{"b", "c"} {
		_, ok = cache.fresh(ref)
		assert.False(t, ok, ref)
	}
}

// TestResolveCacheEvicts covers the cap: the entry kept first goes once one too many is kept.
func TestResolveCacheEvicts(t *testing.T) {
	t.Parallel()

	cache := newResolveCache(newTestClock().now)
	url := signedURL(testEpoch.Add(time.Hour))

	for i := range cacheEntries + 1 {
		cache.keep(strconv.Itoa(i), &resolvedAudio{url: url})
	}

	_, ok := cache.fresh("0")
	assert.False(t, ok, "the oldest entry went")

	for i := 1; i <= cacheEntries; i++ {
		_, ok = cache.fresh(strconv.Itoa(i))
		assert.True(t, ok, "%+v", i)
	}
}

// TestResolveCacheDrop covers dropping a refused format, which leaves a newer one alone, and a
// video marked unavailable, which loses its entry.
func TestResolveCacheDrop(t *testing.T) {
	t.Parallel()

	cache := newResolveCache(newTestClock().now)
	older := &resolvedAudio{url: signedURL(testEpoch.Add(time.Hour))}
	newer := &resolvedAudio{url: signedURL(testEpoch.Add(2 * time.Hour))}

	cache.keep("a", newer)
	cache.drop("a", older)

	_, ok := cache.fresh("a")
	assert.True(t, ok, "a newer format stays")

	cache.drop("a", newer)

	_, ok = cache.fresh("a")
	assert.False(t, ok)

	cache.keep("a", newer)
	cache.markGone("a")

	_, ok = cache.fresh("a")
	assert.False(t, ok)
	assert.True(t, cache.isGone("a"))
	assert.False(t, cache.isGone("b"))
}

// TestResolveCacheFlights covers a second caller joining a resolve in flight, and the end of
// the flight keeping its format.
func TestResolveCacheFlights(t *testing.T) {
	t.Parallel()

	cache := newResolveCache(newTestClock().now)

	_, run, leads := cache.begin("a")
	require.True(t, leads)
	assert.True(t, cache.pending("a"))

	_, joined, second := cache.begin("a")
	assert.False(t, second)
	assert.Same(t, run, joined)

	file := &resolvedAudio{url: signedURL(testEpoch.Add(time.Hour))}
	cache.finish("a", run, file, nil, false)

	<-joined.done
	assert.Same(t, file, joined.file)

	kept, again, third := cache.begin("a")
	assert.Same(t, file, kept)
	assert.Nil(t, again)
	assert.False(t, third)
}
