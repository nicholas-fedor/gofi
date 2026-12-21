// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// startJobs returns jobs over a countingOpener that serves refs a and b, and the opener. The jobs'
// goroutines end before the test does.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Jobs: the jobs.
//   - *countingOpener: the opener.
func startJobs(t *testing.T) (*Jobs, *countingOpener) {
	t.Helper()

	var workers sync.WaitGroup

	t.Cleanup(workers.Wait)

	opener := &countingOpener{frames: map[string]int{"a": 1000, "b": 1000}}

	return NewJobs(opener, nil, &workers), opener
}

// entryOf returns a queue entry of the test source for ref.
//
// Parameters:
//   - ref: the ref.
//   - id: the entry's ID.
//
// Returns:
//   - *queue.Entry: the entry.
func entryOf(ref string, id uint64) *queue.Entry {
	return &queue.Entry{Item: queue.Item{Source: "test", Ref: ref, Title: ref}, ID: id}
}

// TestJobsTake covers matching an open's result to its open.
//
// The current entry's open takes its own result, and the open of the entry to follow takes its own.
// A promoted open takes its result as the current entry's. A result for an open abandoned meanwhile
// is closed and dropped.
func TestJobsTake(t *testing.T) {
	t.Parallel()

	jobs, opener := startJobs(t)
	ctx := t.Context()

	jobs.StartAhead(ctx, entryOf("a", 1), 0, nil)
	stale := <-jobs.Opened()
	jobs.CancelAhead()

	pending, current := jobs.Take(&stale)
	assert.Nil(t, pending, "an abandoned open's result is dropped")
	assert.False(t, current)

	jobs.StartLoading(ctx, entryOf("a", 1), 0, nil, 1)
	jobs.StartAhead(ctx, entryOf("b", 2), 0, nil)

	for range 2 {
		res := <-jobs.Opened()

		taken, forCurrent := jobs.Take(&res)
		require.NotNil(t, taken)

		if forCurrent {
			assert.Equal(t, uint64(1), taken.Entry.ID)
			assert.Equal(t, uint64(1), taken.Chosen)
		} else {
			assert.Equal(t, uint64(2), taken.Entry.ID)
		}

		require.NoError(t, res.Dec.Stream.Close())
	}

	assert.Nil(t, jobs.Loading())
	assert.Nil(t, jobs.Ahead())

	jobs.StartAhead(ctx, entryOf("b", 2), 0, nil)
	promoted := jobs.Promote()

	assert.Nil(t, jobs.Ahead())
	assert.Same(t, promoted, jobs.Loading(), "the open of the entry to follow becomes the current entry's")

	res := <-jobs.Opened()
	pending, current = jobs.Take(&res)
	assert.Same(t, promoted, pending)
	assert.True(t, current, "a promoted open's result is the current entry's")
	require.NoError(t, res.Dec.Stream.Close())

	opened, closed := opener.counts()
	assert.Equal(t, opened, closed, "every decoder is closed")
}

// TestJobsTakeFailure covers an open that fails, which is taken with the failure and leaves nothing
// to close.
func TestJobsTakeFailure(t *testing.T) {
	t.Parallel()

	jobs, _ := startJobs(t)

	jobs.StartLoading(t.Context(), entryOf("gone", 3), 0, []error{errSeek}, 3)

	res := <-jobs.Opened()
	pending, current := jobs.Take(&res)

	require.NotNil(t, pending)
	assert.True(t, current)
	require.ErrorIs(t, res.Err, errMissing)
	assert.Equal(t, []error{errSeek}, pending.Failures)
	assert.Nil(t, res.Dec)
}

// TestJobsReopen covers the seeks waiting for their tracks to reopen. A seek replaced by a later
// one is answered with nil at once, and its result is dropped as stale. The latest seek takes its
// own result, and the caller answers it.
func TestJobsReopen(t *testing.T) {
	t.Parallel()

	jobs, _ := startJobs(t)
	ctx := t.Context()
	item := queue.Item{Source: "test", Ref: "a", Title: "a"}
	first, second := make(chan error, 2), make(chan error, 2)

	jobs.StartReopen(ctx, nil, 1, &item, time.Second, first)
	stale := <-jobs.Reopened()

	jobs.StartReopen(ctx, nil, 1, &item, 2*time.Second, second)
	require.NoError(t, <-first, "a replaced seek is answered with nil")
	assert.Nil(t, jobs.TakeReopen(&stale), "a replaced seek's result is dropped")

	res := <-jobs.Reopened()
	pending := jobs.TakeReopen(&res)

	require.NotNil(t, pending)
	assert.Equal(t, 2*time.Second, pending.Target)
	require.ErrorIs(t, res.Err, audio.ErrNotSeekable)
	assert.Nil(t, jobs.Reopening())

	pending.Answer(res.Err)
	require.ErrorIs(t, <-second, audio.ErrNotSeekable)
	assert.Empty(t, first, "a seek is answered once")
	assert.Empty(t, second, "a seek is answered once")
}
