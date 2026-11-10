// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestResumeAt covers where items resume. An episode stopped partway through resumes where it
// stopped. These start from their start:
//   - an episode never started.
//   - an episode finished.
//   - an episode that is gone.
//   - a ref that names no episode.
//   - an item of another source.
func TestResumeAt(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	lib, podcast := addFeed(t, db, newFeedServer(t, rssWith("Show", "One=g1")))

	episodes, err := Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 1)

	item, id := Item(&podcast, &episodes[0]), episodes[0].ID

	at, ok := lib.ResumeAt(t.Context(), &item)
	assert.False(t, ok, "an episode never started")
	assert.Zero(t, at)

	require.NoError(t, SetPosition(t.Context(), db, id, 95*time.Second))

	at, ok = lib.ResumeAt(t.Context(), &item)
	assert.True(t, ok)
	assert.Equal(t, 95*time.Second, at, "an episode stopped partway through")

	require.NoError(t, MarkFinished(t.Context(), db, id))

	_, ok = lib.ResumeAt(t.Context(), &item)
	assert.False(t, ok, "a finished episode")

	// others lists items that start from their start whatever was saved.
	others := []queue.Item{
		{Source: source.PodcastKey, Ref: Ref(id + 100), Title: "Gone"},
		{Source: source.PodcastKey, Ref: "not-an-id", Title: "Bad"},
		{Source: "local", Ref: item.Ref, Title: "Song"},
	}

	require.NoError(t, SetPosition(t.Context(), db, id, time.Minute))

	for i := range others {
		_, ok = lib.ResumeAt(t.Context(), &others[i])
		assert.False(t, ok, others[i].Title)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, ok = lib.ResumeAt(ctx, &item)
	assert.False(t, ok, "an episode whose progress cannot be read")
}
