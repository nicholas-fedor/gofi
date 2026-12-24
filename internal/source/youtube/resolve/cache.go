// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"net/url"
	"strconv"
	"sync"
	"time"
)

// resolveCache keeps the resolved formats by video ID, in memory only.
//
// It keeps each one until ten minutes before its signed URL expires, so a video that plays, seeks,
// or renews again soon resolves no second time. It holds at most 64 formats and drops the one used
// longest ago first, so the rows that warm do not push out the video that plays.
//
// It also holds the resolves in flight, so a second caller for the same video waits for the first
// one.
//
// For the session, it also keeps the IDs of the videos that:
//   - YouTube reports unavailable.
//   - resolve only with the source's browser cookies.
//   - resolve through yt-dlp first.
type resolveCache struct {
	// botUntil is when resolves try without cookies again after YouTube's bot check, or the zero
	// time.
	botUntil time.Time
	// now reads the clock the expiries count with.
	now func() time.Time
	// entries holds the formats by video ID.
	entries map[string]cacheEntry
	// flights holds the resolves in flight by video ID.
	flights map[string]*flight
	// gone holds the IDs of the videos YouTube reports unavailable.
	gone map[string]bool
	// cookied holds the IDs of the videos that resolve only with the browser cookies.
	cookied map[string]bool
	// indirect holds the IDs of the videos whose URL YouTube gave gofi itself and then refused.
	indirect map[string]bool
	// seq numbers the entries in the order they were last used. The entry with the lowest number is
	// dropped first.
	seq uint64
	// mu guards every field but now.
	mu sync.Mutex
}

// cacheEntry is one kept format.
type cacheEntry struct {
	// expires is when the signed URL stops working.
	expires time.Time
	// file is the format, which no one changes once it is kept.
	file *Audio
	// seq is when the entry was last used, in the cache's numbering.
	seq uint64
}

// flight is a resolve in flight, which callers for the same video wait for.
type flight struct {
	// err is why the resolve failed, set before done closes.
	err error
	// done closes once the resolve ends.
	done chan struct{}
	// file is the resolved format, set before done closes.
	file *Audio
	// abandoned reports whether the resolve ended because its own caller stopped waiting, so a
	// caller still waiting resolves again itself.
	abandoned bool
}

// Keeping resolves.
const (
	// cacheEntries is the most formats the cache keeps.
	cacheEntries = 64
	// freshMargin is how long before its URL expires an entry stops being used, so a stream opened
	// from it has time for its first requests.
	freshMargin = 10 * time.Minute
	// expireParam is the query parameter of a signed media URL that says when it expires, in Unix
	// seconds.
	expireParam = "expire"
)

// newResolveCache returns an empty cache whose expiries count with now.
//
// Parameters:
//   - now: reads the clock, [time.Now] outside tests.
//
// Returns:
//   - *resolveCache: the cache.
func newResolveCache(now func() time.Time) *resolveCache {
	return &resolveCache{
		botUntil: time.Time{}, now: now, entries: map[string]cacheEntry{}, flights: map[string]*flight{},
		gone: map[string]bool{}, cookied: map[string]bool{}, indirect: map[string]bool{},
		seq: 0, mu: sync.Mutex{},
	}
}

// Drop forgets the video's format whose URL YouTube refused, but not a newer format another open
// kept.
//
// YouTube may refuse the next URL too when it refuses one it gave gofi itself before that expires. The
// video then resolves through yt-dlp first for the session.
//
// Parameters:
//   - ref: the video ID.
//   - file: the format whose URL was refused.
func (c *resolveCache) Drop(ref string, file *Audio) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if kept, ok := c.entries[ref]; ok && kept.file == file {
		delete(c.entries, ref)
	}

	expires, dated := urlExpiry(file.URL)
	if file.asked && (!dated || c.now().Before(expires)) {
		c.indirect[ref] = true
	}
}

// MarkGone records that YouTube reports the video unavailable, for the session.
//
// Parameters:
//   - ref: the video ID.
func (c *resolveCache) MarkGone(ref string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.gone[ref] = true
	delete(c.entries, ref)
}

// Unavailable reports whether YouTube reported the video removed, private, or blocked where the
// user is this session.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - bool: whether the video is marked.
func (c *resolveCache) Unavailable(ref string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.gone[ref]
}

// begin returns the video's fresh format, or the resolve in flight for it, or starts one that the
// caller runs and ends with finish.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - *Audio: the fresh format, or nil.
//   - *flight: the resolve to wait for or to run, or nil with a fresh format.
//   - bool: whether the caller runs the resolve.
func (c *resolveCache) begin(ref string) (*Audio, *flight, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if kept, ok := c.freshLocked(ref); ok {
		return kept, nil, false
	}

	if running, ok := c.flights[ref]; ok {
		return nil, running, false
	}

	running := &flight{err: nil, done: make(chan struct{}), file: nil, abandoned: false}

	c.flights[ref] = running

	return nil, running, true
}

// botChecked records that YouTube's bot check refused a resolve without cookies. Every video
// resolves with them for the next ten minutes.
func (c *resolveCache) botChecked() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.botUntil = c.now().Add(botPause)
}

// finish ends a resolve the caller ran, keeps the format, and wakes the callers waiting.
//
// Parameters:
//   - ref: the video ID.
//   - run: the resolve begin started.
//   - file: the format, or nil.
//   - err: why the resolve failed, or nil.
//   - abandoned: whether it failed because its caller stopped waiting.
func (c *resolveCache) finish(ref string, run *flight, file *Audio, err error, abandoned bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.flights[ref] == run {
		delete(c.flights, ref)
	}

	if err == nil {
		c.keepLocked(ref, file)
	}

	run.file, run.err, run.abandoned = file, err, abandoned

	close(run.done)
}

// fresh returns the video's format while its URL has more than ten minutes left.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - *Audio: the format.
//   - bool: whether a fresh one is kept.
func (c *resolveCache) fresh(ref string) (*Audio, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.freshLocked(ref)
}

// freshLocked is fresh, with mu held. It drops a stale entry and marks a fresh one as used.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - *Audio: the format.
//   - bool: whether a fresh one is kept.
func (c *resolveCache) freshLocked(ref string) (*Audio, bool) {
	kept, ok := c.entries[ref]
	if !ok {
		return nil, false
	}

	if !c.now().Add(freshMargin).Before(kept.expires) {
		delete(c.entries, ref)

		return nil, false
	}

	c.seq++

	kept.seq = c.seq
	c.entries[ref] = kept

	return kept.file, true
}

// isIndirect reports whether a video resolves through yt-dlp first.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - bool: whether YouTube refused the URL it gave gofi for it.
func (c *resolveCache) isIndirect(ref string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.indirect[ref]
}

// keep keeps a video's format.
//
// Parameters:
//   - ref: the video ID.
//   - file: the format.
func (c *resolveCache) keep(ref string, file *Audio) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.keepLocked(ref, file)
}

// keepLocked keeps a format whose URL says when it expires and has more than ten minutes left,
// dropping the entry used longest ago beyond 64. A format whose URL says nothing of its expiry is not kept.
//
// Parameters:
//   - ref: the video ID.
//   - file: the format.
func (c *resolveCache) keepLocked(ref string, file *Audio) {
	expires, ok := urlExpiry(file.URL)
	if !ok || !c.now().Add(freshMargin).Before(expires) {
		return
	}

	c.seq++

	c.entries[ref] = cacheEntry{expires: expires, file: file, seq: c.seq}

	for len(c.entries) > cacheEntries {
		oldest, first := "", uint64(0)

		for id, entry := range c.entries {
			if oldest == "" || entry.seq < first {
				oldest, first = id, entry.seq
			}
		}

		delete(c.entries, oldest)
	}
}

// needCookies records that a video needed the browser cookies, for the session.
//
// Parameters:
//   - ref: the video ID.
func (c *resolveCache) needCookies(ref string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cookied[ref] = true
}

// pending reports whether the video has a fresh format or a resolve in flight, which a warm joins
// without a slot of its own.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - bool: whether either is there.
func (c *resolveCache) pending(ref string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, running := c.flights[ref]
	_, kept := c.freshLocked(ref)

	return running || kept
}

// wantsCookies reports whether a video resolves with the browser cookies first. One that needed
// them before does, and so does any while the bot check's pause lasts.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - bool: whether to skip the resolve without cookies.
func (c *resolveCache) wantsCookies(ref string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.cookied[ref] || c.now().Before(c.botUntil)
}

// urlExpiry reads when a signed media URL expires from its expire parameter.
//
// Parameters:
//   - raw: the URL, or "".
//
// Returns:
//   - [time.Time]: the expiry.
//   - bool: whether the URL says it.
func urlExpiry(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, false
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return time.Time{}, false
	}

	unix, err := strconv.ParseInt(parsed.Query().Get(expireParam), 10, 64)
	if err != nil || unix <= 0 {
		return time.Time{}, false
	}

	return time.Unix(unix, 0), true
}
