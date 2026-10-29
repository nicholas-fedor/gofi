// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSearch covers searching the podcasts and their episodes:
//   - every word must match, in any case.
//   - a podcast matches by its title or author, and an episode by its title.
//   - the limit holds.
//   - LIKE's wildcards in a query match only themselves.
func TestSearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)

	addFeed(t, db, newFeedServer(t, rssFeed))
	addFeed(t, db, newFeedServer(t, rssWith("Radiolab", "The Kerala Story=k1", "Mid_way=p1", "Other=o1")))

	podcasts, err := SearchPodcasts(ctx, db, "HIRWAY song", 10)
	require.NoError(t, err)
	require.Len(t, podcasts, 1)
	assert.Equal(t, "Song Exploder", podcasts[0].Title)

	episodes, err := SearchEpisodes(ctx, db, "kerala", 10)
	require.NoError(t, err)
	require.Len(t, episodes, 2)
	assert.Equal(t, "The Kerala Story", episodes[0].Title, "newest first")

	episodes, err = SearchEpisodes(ctx, db, "kerala", 1)
	require.NoError(t, err)
	assert.Len(t, episodes, 1)

	episodes, err = SearchEpisodes(ctx, db, "_", 10)
	require.NoError(t, err)
	require.Len(t, episodes, 1)
	assert.Equal(t, "Mid_way", episodes[0].Title)

	episodes, err = SearchEpisodes(ctx, db, "%", 10)
	require.NoError(t, err)
	assert.Empty(t, episodes)

	episodes, err = SearchEpisodes(ctx, db, "  ", 10)
	require.NoError(t, err)
	assert.Empty(t, episodes)

	podcasts, err = SearchPodcasts(ctx, db, "radiolab", 0)
	require.NoError(t, err)
	assert.Empty(t, podcasts)
}
