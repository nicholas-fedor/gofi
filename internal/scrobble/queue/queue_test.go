// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// The services the queue tests send to, as the scrobbler names them.
const (
	// listenBrainz names ListenBrainz.
	listenBrainz = "listenbrainz"
	// lastfm names Last.fm.
	lastfm = "lastfm"
)

// testBatch is the most plays one read takes in the tests, as many as one Last.fm submission.
const testBatch = 50

// queueNow is the time the queue tests run at.
var queueNow = time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)

// openStore opens a database in a fresh directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// angel returns a play of a local track of known length with its tags, for service, that started
// at.
//
// Parameters:
//   - service: where the play goes.
//   - at: when the play started.
//
// Returns:
//   - *Entry: the play.
func angel(service string, at time.Time) *Entry {
	return &Entry{
		At: at, Service: service, Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
		Ref: "/music/angel.flac", Length: 6*time.Minute + 19*time.Second, ID: 0, Attempts: 0,
	}
}

// mustAdd queues a play, due at now, and fails the test when it cannot.
//
// Parameters:
//   - t: the test.
//   - q: the queue.
//   - play: the play.
//   - now: the current time.
func mustAdd(t *testing.T, q *Queue, play *Entry, now time.Time) {
	t.Helper()

	_, err := q.Add(t.Context(), play, now)
	require.NoError(t, err)
}

// TestQueueDue covers reading due plays:
//   - one service's only.
//   - the oldest play first.
//   - every field kept.
//   - none whose next try has not come.
func TestQueueDue(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := New(openStore(t))
	song := &Entry{
		At: queueNow.Add(-2 * time.Hour), Service: listenBrainz, Artist: "", Title: "Song", Album: "", Ref: "s1",
		Length: 0, ID: 0, Attempts: 0,
	}

	mustAdd(t, q, angel(listenBrainz, queueNow.Add(-time.Hour)), queueNow)
	mustAdd(t, q, song, queueNow)
	mustAdd(t, q, angel(lastfm, queueNow.Add(-time.Hour)), queueNow.Add(time.Minute))

	plays, err := q.Due(ctx, listenBrainz, queueNow, testBatch)
	require.NoError(t, err)
	require.Len(t, plays, 2)
	assert.Equal(t, "Song", plays[0].Title, "the oldest play goes first")

	want := angel(listenBrainz, time.Unix(queueNow.Add(-time.Hour).Unix(), 0))
	want.ID = plays[1].ID
	assert.Equal(t, *want, plays[1], "a queued play keeps what the services need")

	plays, err = q.Due(ctx, lastfm, queueNow, testBatch)
	require.NoError(t, err)
	assert.Empty(t, plays, "the Last.fm play is due in a minute")

	services, err := q.DueServices(ctx, queueNow.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []string{lastfm, listenBrainz}, services)

	next, ok, err := q.Next(ctx)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.True(t, next.Equal(queueNow), "the earliest next try")
}

// TestQueueBatch covers a long queue: one read takes the oldest 50 plays, the most Last.fm
// takes at once.
func TestQueueBatch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := New(openStore(t))

	for i := range 120 {
		mustAdd(t, q, angel(lastfm, queueNow.Add(time.Duration(i)*time.Minute)), queueNow)
	}

	plays, err := q.Due(ctx, lastfm, queueNow, testBatch)
	require.NoError(t, err)
	require.Len(t, plays, testBatch)
	assert.True(t, plays[0].At.Equal(queueNow))
	assert.True(t, plays[testBatch-1].At.Equal(queueNow.Add(49*time.Minute)))
}

// TestQueueRetry covers putting plays off. Each failure counts. The next try waits a minute,
// then twice as long after each failure, up to an hour.
func TestQueueRetry(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := New(openStore(t))

	mustAdd(t, q, angel(listenBrainz, queueNow), queueNow)

	waits := []time.Duration{
		time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute,
		time.Hour, time.Hour,
	}

	at := queueNow

	for i, wait := range waits {
		plays, err := q.Due(ctx, listenBrainz, at, testBatch)
		require.NoError(t, err)
		require.Len(t, plays, 1, "try %d", i+1)
		assert.Equal(t, i, plays[0].Attempts)

		require.NoError(t, q.Retry(ctx, plays, at))

		plays, err = q.Due(ctx, listenBrainz, at.Add(wait-time.Second), testBatch)
		require.NoError(t, err)
		assert.Empty(t, plays, "a second before the wait of %s ends", wait)

		at = at.Add(wait)
	}

	assert.Equal(t, lastRetry, backoff(100), "the wait never passes an hour")
}

// TestQueueExpire covers the 14-day limit: older plays are dropped, newer ones stay.
func TestQueueExpire(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := New(openStore(t))
	recent := angel(lastfm, queueNow.Add(-maxAge+time.Hour))

	mustAdd(t, q, angel(lastfm, queueNow.Add(-maxAge-time.Second)), queueNow)
	mustAdd(t, q, recent, queueNow)

	dropped, err := q.Expire(ctx, queueNow)
	require.NoError(t, err)
	assert.Equal(t, int64(1), dropped)

	plays, err := q.Due(ctx, lastfm, queueNow, testBatch)
	require.NoError(t, err)
	require.Len(t, plays, 1)
	assert.True(t, plays[0].At.Equal(recent.At))

	require.NoError(t, q.Remove(ctx, plays))

	_, ok, err := q.Next(ctx)
	require.NoError(t, err)
	assert.False(t, ok, "an empty queue has nothing due")
}

// TestQueueClosed covers the failures of a closed database, which each call reports.
func TestQueueClosed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	q := New(db)
	play := angel(lastfm, queueNow)

	require.NoError(t, db.Close())

	_, err := q.Add(ctx, play, queueNow)
	require.Error(t, err)

	play.ID = 1
	require.Error(t, q.Retry(ctx, []Entry{*play}, queueNow))

	_, err = q.Due(ctx, lastfm, queueNow, testBatch)
	require.Error(t, err)

	_, err = q.DueServices(ctx, queueNow)
	require.Error(t, err)

	_, err = q.Expire(ctx, queueNow)
	require.Error(t, err)

	_, _, err = q.Next(ctx)
	require.Error(t, err)

	_, err = Counts(ctx, db)
	require.Error(t, err)
}

// TestCounts covers counting the plays that wait for each service, and making a service's plays
// due or dropping them within a caller's transaction.
func TestCounts(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	q := New(db)

	mustAdd(t, q, angel(listenBrainz, queueNow), queueNow.Add(time.Hour))
	mustAdd(t, q, angel(listenBrainz, queueNow), queueNow.Add(time.Hour))
	mustAdd(t, q, angel(lastfm, queueNow), queueNow)

	counts, err := Counts(ctx, db)
	require.NoError(t, err)
	assert.ElementsMatch(t, []Count{{Service: listenBrainz, Plays: 2}, {Service: lastfm, Plays: 1}}, counts)

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error { return Wake(ctx, tx, listenBrainz, queueNow) }))

	plays, err := q.Due(ctx, listenBrainz, queueNow, testBatch)
	require.NoError(t, err)
	assert.Len(t, plays, 2, "the woken plays are due")

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error { return Forget(ctx, tx, listenBrainz) }))

	counts, err = Counts(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, []Count{{Service: lastfm, Plays: 1}}, counts)
}
