// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
)

// TestSearcher covers the scripted source. It answers with its reply and records each search's
// query and limit. A reply that waits fails once its context ends.
func TestSearcher(t *testing.T) {
	t.Parallel()

	src := &Searcher{Reply: AnswerWith(0, SearchResults(), nil)}

	found, err := src.Search(t.Context(), "boards", media.KindAll, 10)
	require.NoError(t, err)
	assert.Equal(t, SearchResults(), found)

	queries, limits := src.Asked()
	assert.Equal(t, []string{"boards"}, queries)
	assert.Equal(t, []int{10}, limits)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = AnswerWith(time.Hour, media.Results{}, nil)(ctx)
	require.ErrorIs(t, err, context.Canceled)

	_, err = Hangs(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

// TestSearchAsker covers the scripted asker: a scripted answer, a source asked itself with its
// scripted time, and a pending source that answers only once its context ends.
func TestSearchAsker(t *testing.T) {
	t.Parallel()

	asker := SearchAsker{
		Answers: map[string]search.Answer{source.LocalKey: {Results: SearchResults(), Took: 18 * time.Millisecond}},
		Took:    map[string]time.Duration{SearchNavidromeKey: 41 * time.Millisecond},
		Pending: []string{JellyfinKey},
	}

	members := IdleSearchMembers(t)
	byKey := map[string]search.Participant{}

	for _, member := range members {
		byKey[member.Key] = member
	}

	answer := asker.Ask(t.Context(), byKey[source.LocalKey], "boards", media.KindAll, 10)
	assert.Equal(t, 18*time.Millisecond, answer.Took)
	assert.Equal(t, SearchResults(), answer.Results)

	answer = asker.Ask(t.Context(), byKey[SearchNavidromeKey], "boards", media.KindAll, 10)
	require.NoError(t, answer.Err)
	assert.Equal(t, 41*time.Millisecond, answer.Took)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	answer = asker.Ask(ctx, byKey[JellyfinKey], "boards", media.KindAll, 10)
	require.ErrorIs(t, answer.Err, context.Canceled)
}

// TestSearchMembers covers the search boards' sources: Plex out of search, the rest in it.
func TestSearchMembers(t *testing.T) {
	t.Parallel()

	members := IdleSearchMembers(t)
	require.Len(t, members, 4)

	for _, member := range members {
		assert.Equal(t, member.Key != SearchPlexKey, member.InSearch, member.Key)
	}
}
