// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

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

// newTestClock returns a clock at noon UTC on October 16, 2026, when the tests' clocks start.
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

// TestResolveCacheFresh covers hits until a margin before the URL expires. The cache keeps no
// format whose URL says nothing of its expiry and none already inside the margin.
func TestResolveCacheFresh(t *testing.T) {
	t.Parallel()

	clock := newTestClock()
	cache := newResolveCache(clock.now)
	file := &Audio{URL: signedURL(testEpoch.Add(time.Hour))}

	cache.keep("a", file)

	got, ok := cache.fresh("a")
	require.True(t, ok)
	assert.Same(t, file, got)

	clock.advance(time.Hour - freshMargin)

	_, ok = cache.fresh("a")
	assert.False(t, ok, "an entry stops inside the margin")

	cache.keep("b", &Audio{URL: "https://example.com/a?sig=1"})
	cache.keep("c", &Audio{URL: signedURL(clock.now().Add(freshMargin / 2))})

	for _, ref := range []string{"b", "c"} {
		_, ok = cache.fresh(ref)
		assert.False(t, ok, ref)
	}
}

// TestResolveCacheEvicts covers the cap, which drops the entry used longest ago once one too many is
// kept. A video that plays stays while others warm.
func TestResolveCacheEvicts(t *testing.T) {
	t.Parallel()

	cache := newResolveCache(newTestClock().now)
	url := signedURL(testEpoch.Add(time.Hour))

	for i := range cacheEntries {
		cache.keep(strconv.Itoa(i), &Audio{URL: url})
	}

	_, ok := cache.fresh("0")
	require.True(t, ok)

	cache.keep(strconv.Itoa(cacheEntries), &Audio{URL: url})

	_, ok = cache.fresh("1")
	assert.False(t, ok, "the entry used longest ago went")

	_, ok = cache.fresh("0")
	assert.True(t, ok, "the entry in use stayed")

	for i := 2; i <= cacheEntries; i++ {
		_, ok = cache.fresh(strconv.Itoa(i))
		assert.True(t, ok, "%+v", i)
	}
}

// TestResolveCacheDrop covers dropping a refused format, which leaves a newer format alone, and a
// video marked unavailable, which loses its entry.
func TestResolveCacheDrop(t *testing.T) {
	t.Parallel()

	cache := newResolveCache(newTestClock().now)
	older := &Audio{URL: signedURL(testEpoch.Add(time.Hour))}
	newer := &Audio{URL: signedURL(testEpoch.Add(2 * time.Hour))}

	cache.keep("a", newer)
	cache.Drop("a", older)

	_, ok := cache.fresh("a")
	assert.True(t, ok, "a newer format stays")

	cache.Drop("a", newer)

	_, ok = cache.fresh("a")
	assert.False(t, ok)

	cache.keep("a", newer)
	cache.MarkGone("a")

	_, ok = cache.fresh("a")
	assert.False(t, ok)
	assert.True(t, cache.Unavailable("a"))
	assert.False(t, cache.Unavailable("b"))
}

// TestResolveCacheIndirect covers dropping a refused format. The video resolves through yt-dlp first from
// then on when YouTube gave gofi the URL itself and the URL had not expired.
func TestResolveCacheIndirect(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		url    string
		direct bool
		want   bool
	}{
		"direct":          {url: signedURL(testEpoch.Add(time.Hour)), direct: true, want: true},
		"direct, undated": {url: "https://rr1---sn-fake.googlevideo.com/videoplayback", direct: true, want: true},
		"direct, expired": {url: signedURL(testEpoch), direct: true, want: false},
		"from yt-dlp":     {url: signedURL(testEpoch.Add(time.Hour)), direct: false, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cache := newResolveCache(newTestClock().now)

			cache.Drop("a", &Audio{URL: tt.url, asked: tt.direct})

			assert.Equal(t, tt.want, cache.isIndirect("a"))
			assert.False(t, cache.isIndirect("b"))
		})
	}
}

// TestResolveCacheFlights covers a second caller joining a resolve in flight, and the end of the
// flight keeping its format.
func TestResolveCacheFlights(t *testing.T) {
	t.Parallel()

	cache := newResolveCache(newTestClock().now)

	_, run, leads := cache.begin("a")
	require.True(t, leads)
	assert.True(t, cache.pending("a"))

	_, joined, second := cache.begin("a")
	assert.False(t, second)
	assert.Same(t, run, joined)

	file := &Audio{URL: signedURL(testEpoch.Add(time.Hour))}
	cache.finish("a", run, file, nil, false)

	<-joined.done
	assert.Same(t, file, joined.file)

	kept, again, third := cache.begin("a")
	assert.Same(t, file, kept)
	assert.Nil(t, again)
	assert.False(t, third)
}
