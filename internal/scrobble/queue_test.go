// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// queueNow is the time the queue tests run at.
var queueNow = time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)

// TestQueueDue covers reading due plays: one service's only, the oldest play first, with every
// field kept, and none whose next try has not come.
func TestQueueDue(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := &queue{db: openStore(t)}
	later := counted(angel, queueNow.Add(-time.Hour))
	earlier := counted(Track{Source: "navidrome:3", Ref: "s1", Artist: "", Title: "Song", Album: "", Length: 0},
		queueNow.Add(-2*time.Hour))

	require.NoError(t, q.add(ctx, ListenBrainz, &later, queueNow))
	require.NoError(t, q.add(ctx, ListenBrainz, &earlier, queueNow))
	require.NoError(t, q.add(ctx, Lastfm, &later, queueNow.Add(time.Minute)))

	plays, err := q.due(ctx, ListenBrainz, queueNow)
	require.NoError(t, err)
	require.Len(t, plays, 2)
	assert.Equal(t, "Song", plays[0].track.Title, "the oldest play goes first")
	assert.Equal(t, row{
		at: time.Unix(queueNow.Add(-time.Hour).Unix(), 0), service: ListenBrainz, id: plays[1].id, attempts: 0,
		track: Track{
			Source: "", Ref: angel.Ref, Artist: angel.Artist, Title: angel.Title, Album: angel.Album,
			Length: angel.Length, Radio: false,
		},
	}, plays[1], "a queued play keeps what the services need")

	plays, err = q.due(ctx, Lastfm, queueNow)
	require.NoError(t, err)
	assert.Empty(t, plays, "the Last.fm play is due in a minute")

	services, err := q.dueServices(ctx, queueNow.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []string{Lastfm, ListenBrainz}, services)

	next, ok, err := q.next(ctx)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.True(t, next.Equal(queueNow), "the earliest next try")
}

// TestQueueBatch covers a long queue: one read takes the oldest 50 plays, the most Last.fm
// takes at once.
func TestQueueBatch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := &queue{db: openStore(t)}

	for i := range 120 {
		play := counted(angel, queueNow.Add(time.Duration(i)*time.Minute))
		require.NoError(t, q.add(ctx, Lastfm, &play, queueNow))
	}

	plays, err := q.due(ctx, Lastfm, queueNow)
	require.NoError(t, err)
	require.Len(t, plays, batchSize)
	assert.True(t, plays[0].at.Equal(queueNow))
	assert.True(t, plays[batchSize-1].at.Equal(queueNow.Add(49*time.Minute)))
}

// TestQueueRetry covers putting plays off: each failure counts, and the next try waits a
// minute, then twice as long after each failure, up to an hour.
func TestQueueRetry(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	q := &queue{db: openStore(t)}
	play := counted(angel, queueNow)

	require.NoError(t, q.add(ctx, ListenBrainz, &play, queueNow))

	waits := []time.Duration{
		time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute,
		time.Hour, time.Hour,
	}

	at := queueNow

	for i, wait := range waits {
		plays, err := q.due(ctx, ListenBrainz, at)
		require.NoError(t, err)
		require.Len(t, plays, 1, "try %d", i+1)
		assert.Equal(t, i, plays[0].attempts)

		require.NoError(t, q.retry(ctx, plays, at))

		plays, err = q.due(ctx, ListenBrainz, at.Add(wait-time.Second))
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
	q := &queue{db: openStore(t)}
	old := counted(angel, queueNow.Add(-maxAge-time.Second))
	recent := counted(angel, queueNow.Add(-maxAge+time.Hour))

	require.NoError(t, q.add(ctx, Lastfm, &old, queueNow))
	require.NoError(t, q.add(ctx, Lastfm, &recent, queueNow))

	dropped, err := q.expire(ctx, queueNow)
	require.NoError(t, err)
	assert.Equal(t, int64(1), dropped)

	plays, err := q.due(ctx, Lastfm, queueNow)
	require.NoError(t, err)
	require.Len(t, plays, 1)
	assert.True(t, plays[0].at.Equal(recent.at))

	require.NoError(t, q.remove(ctx, plays))

	_, ok, err := q.next(ctx)
	require.NoError(t, err)
	assert.False(t, ok, "an empty queue has nothing due")
}

// TestQueueClosed covers the failures of a closed database, which each call reports.
func TestQueueClosed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	q := &queue{db: db}
	play := counted(angel, queueNow)

	require.NoError(t, db.Close())

	require.Error(t, q.add(ctx, Lastfm, &play, queueNow))
	require.Error(t, q.retry(ctx, []row{{at: queueNow, track: angel, service: Lastfm, id: 1, attempts: 0}}, queueNow))

	_, err := q.due(ctx, Lastfm, queueNow)
	require.Error(t, err)

	_, err = q.dueServices(ctx, queueNow)
	require.Error(t, err)

	_, err = q.expire(ctx, queueNow)
	require.Error(t, err)

	_, _, err = q.next(ctx)
	require.Error(t, err)
}
