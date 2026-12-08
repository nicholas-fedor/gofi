// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// timedSource is a source that returns from every search after a set delay, or never when it
// hangs.
type timedSource struct {
	// found is the answer to every search.
	found catalog.Results
	// delay is how long the source takes to answer.
	delay time.Duration
	// asked counts the searches.
	asked atomic.Int32
	// hangs reports whether the source waits for its context to end instead of answering.
	hangs bool
}

// reply is one source's answer as a caller receives it.
type reply struct {
	// key is the source's key.
	key string
	// answer is the source's answer.
	answer search.Answer
	// at is when the answer arrived, from the start of the search.
	at time.Duration
}

var _ source.Searcher = (*timedSource)(nil)

// TestSearchEverySource covers a search of every source as the TUI runs it. Targets picks the
// sources in search, and one Ask per source runs at once. The answer of a quick source arrives
// while an unreachable one is still being waited for. The unreachable one times out alone. A
// source out of search is asked only by a search scoped to it. synctest also fails the test if
// any Ask leaves a goroutine behind.
func TestSearchEverySource(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		local := &timedSource{found: kindOfBlue("local"), delay: 18 * time.Millisecond}
		attic := &timedSource{hangs: true}
		plex := &timedSource{found: kindOfBlue("plex:7"), delay: 300 * time.Millisecond}

		all := []search.Participant{
			{Searcher: local, Key: "local", Name: "Local", InSearch: true},
			{Searcher: attic, Key: "subsonic:3", Name: "attic", InSearch: true},
			{Searcher: plex, Key: "plex:7", Name: "plex", InSearch: false},
		}

		got := askAll(t.Context(), search.Targets(all, ""), "kind of blue", 10)
		require.Len(t, got, 2)

		assert.Equal(t, "local", got[0].key)
		assert.Equal(t, 18*time.Millisecond, got[0].at)
		require.NoError(t, got[0].answer.Err)
		assert.Equal(t, kindOfBlue("local"), got[0].answer.Results)
		assert.Equal(t, 18*time.Millisecond, got[0].answer.Took)

		assert.Equal(t, "subsonic:3", got[1].key)
		assert.Equal(t, search.DefaultTimeout, got[1].at)
		assert.Equal(t, search.StatusTimedOut, got[1].answer.Status())
		assert.Equal(t, catalog.Results{}, got[1].answer.Results)
		assert.Equal(t, search.DefaultTimeout, got[1].answer.Took)

		assert.Zero(t, plex.asked.Load())

		got = askAll(t.Context(), search.Targets(all, "plex"), "kind of blue", 50)
		require.Len(t, got, 1)

		assert.Equal(t, "plex:7", got[0].key)
		require.NoError(t, got[0].answer.Err)
		assert.Equal(t, kindOfBlue("plex:7"), got[0].answer.Results)
		assert.Equal(t, 300*time.Millisecond, got[0].answer.Took)

		assert.Equal(t, int32(1), local.asked.Load())
		assert.Equal(t, int32(1), attic.asked.Load())
		assert.Equal(t, int32(1), plex.asked.Load())
	})
}

// Search answers with the source's matches after its delay. A source that hangs gives the
// context's error instead, and so does a context that ends first.
//
// Parameters:
//   - ctx: the search's context.
//   - _: unused.
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - catalog.Results: the source's matches, or none on an error.
//   - error: the context's error, or nil.
func (s *timedSource) Search(ctx context.Context, _ string, _ catalog.Kind, _ int) (catalog.Results, error) {
	s.asked.Add(1)

	var answered <-chan time.Time
	if !s.hangs {
		answered = time.After(s.delay)
	}

	select {
	case <-answered:
		return s.found, nil
	case <-ctx.Done():
		return catalog.Results{}, ctx.Err()
	}
}

// askAll asks every target at once with one Ask each, as the TUI's batch of commands does. It
// returns the replies in the order they arrive.
//
// Parameters:
//   - ctx: the context every Ask runs under.
//   - targets: the participants to ask.
//   - query: the search text.
//   - limit: the most matches of each kind.
//
// Returns:
//   - []reply: the replies in the order they arrive.
func askAll(ctx context.Context, targets []search.Participant, query string, limit int) []reply {
	start := time.Now()
	replies := make(chan reply)

	var wg sync.WaitGroup

	for _, target := range targets {
		wg.Go(func() {
			answer := search.Ask(ctx, target.Searcher, query, catalog.KindAll, limit, search.DefaultTimeout)
			replies <- reply{key: target.Key, answer: answer, at: time.Since(start)}
		})
	}

	got := make([]reply, 0, len(targets))
	for range targets {
		got = append(got, <-replies)
	}

	wg.Wait()

	return got
}

// kindOfBlue returns the matches a source finds for Kind of Blue, under the source's key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - catalog.Results: the matches.
func kindOfBlue(key string) catalog.Results {
	return catalog.Results{
		Artists: []catalog.Artist{{Source: key, Ref: "ar-1", Name: "Miles Davis", Albums: 4}},
		Albums: []catalog.Album{{
			Source: key, Ref: "al-1", Title: "Kind of Blue", Artist: "Miles Davis", Year: 1959, Tracks: 5,
			Duration: 45*time.Minute + 44*time.Second,
		}},
		Tracks: []catalog.Track{{
			Source: key, Ref: "tr-1", Title: "Blue in Green", Artist: "Miles Davis", Album: "Kind of Blue",
			Year: 1959, Duration: 5*time.Minute + 37*time.Second,
		}},
	}
}
