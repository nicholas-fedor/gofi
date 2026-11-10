// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEpisodesLimit covers listing a podcast's episodes newest first, all of them or up to a
// limit.
func TestEpisodesLimit(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	_, podcast := addFeed(t, db, newFeedServer(t, rssWith("Show", "Three=g3", "Two=g2", "One=g1")))

	all, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, all, 3)
	assert.Equal(t, "Three", all[0].Title)

	two, err := Episodes(ctx, db, podcast.ID, 2)
	require.NoError(t, err)
	assert.Len(t, two, 2)

	_, err = EpisodeByID(ctx, db, all[0].ID+all[1].ID+all[2].ID)
	require.ErrorIs(t, err, ErrNoEpisode)
}

// TestKept covers which episodes gofi keeps, by their queue refs:
//   - the kept ones are kept.
//   - an episode no row has, a ref that is no episode's and no refs at all keep none.
//   - a closed store fails.
func TestKept(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	_, podcast := addFeed(t, db, newFeedServer(t, rssWith("Show", "Two=g2", "One=g1")))

	all, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, all, 2)

	gone := Ref(all[0].ID + all[1].ID)

	kept, err := Kept(ctx, db, []string{Ref(all[0].ID), Ref(all[1].ID), gone, "not-an-episode"})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{Ref(all[0].ID): true, Ref(all[1].ID): true}, kept)

	none, err := Kept(ctx, db, nil)
	require.NoError(t, err)
	assert.Empty(t, none)

	require.NoError(t, db.Close())

	_, err = Kept(ctx, db, []string{Ref(all[0].ID)})
	require.Error(t, err)
}

// TestPickEpisode covers naming an episode:
//   - with no name, the newest one stopped partway, else the newest one not finished, else the
//     newest.
//   - a number, counting from the newest.
//   - a title or part of one.
//   - a number out of range, a part several titles hold and a podcast without episodes, which
//     are refused.
func TestPickEpisode(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	_, podcast := addFeed(t, db, newFeedServer(t, rssWith("Show", "Part Three=g3", "Part Two=g2", "Intro=g1")))

	all, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, all, 3)

	pick := func(name string) (string, error) {
		episode, pickErr := PickEpisode(ctx, db, &podcast, name)

		return episode.Title, pickErr
	}

	title, err := pick("")
	require.NoError(t, err)
	assert.Equal(t, "Part Three", title, "the newest when none was started")

	require.NoError(t, MarkFinished(ctx, db, all[0].ID))

	title, err = pick("")
	require.NoError(t, err)
	assert.Equal(t, "Part Two", title, "the newest not finished")

	require.NoError(t, SetPosition(ctx, db, all[2].ID, time.Minute))

	title, err = pick("")
	require.NoError(t, err)
	assert.Equal(t, "Intro", title, "the one stopped partway")

	title, err = pick("2")
	require.NoError(t, err)
	assert.Equal(t, "Part Two", title)

	title, err = pick("intro")
	require.NoError(t, err)
	assert.Equal(t, "Intro", title)

	_, err = pick("4")
	require.ErrorIs(t, err, ErrNoEpisode)

	_, err = pick("0")
	require.ErrorIs(t, err, ErrNoEpisode)

	_, err = pick("Part")
	require.ErrorIs(t, err, ErrAmbiguous)

	_, err = pick("missing")
	require.ErrorIs(t, err, ErrNoEpisode)

	for _, episode := range all {
		require.NoError(t, MarkFinished(ctx, db, episode.ID))
	}

	title, err = pick("")
	require.NoError(t, err)
	assert.Equal(t, "Part Three", title, "the newest once all are finished")

	_, empty := addFeed(t, db, newFeedServer(t, rssWith("Empty")))

	_, err = PickEpisode(ctx, db, &empty, "")
	require.ErrorIs(t, err, ErrNoEpisode)
}

// TestProgressColumns covers recording how far an episode played. A position marks it not
// finished. Finishing it starts it over.
func TestProgressColumns(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	_, podcast := addFeed(t, db, newFeedServer(t, rssWith("Show", "One=g1")))

	all, err := Episodes(ctx, db, podcast.ID, 0)
	require.NoError(t, err)
	require.Len(t, all, 1)

	id := all[0].ID

	require.NoError(t, MarkFinished(ctx, db, id))

	episode, err := EpisodeByID(ctx, db, id)
	require.NoError(t, err)
	assert.True(t, episode.Finished)
	assert.Zero(t, episode.Position)

	require.NoError(t, SetPosition(ctx, db, id, 95*time.Second))

	episode, err = EpisodeByID(ctx, db, id)
	require.NoError(t, err)
	assert.False(t, episode.Finished, "playing it again makes it unfinished")
	assert.Equal(t, 95*time.Second, episode.Position)

	require.NoError(t, SetPosition(ctx, db, id, -time.Second))

	episode, err = EpisodeByID(ctx, db, id)
	require.NoError(t, err)
	assert.Zero(t, episode.Position)
}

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
