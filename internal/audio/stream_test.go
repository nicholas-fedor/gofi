// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLiveFeed covers what a feed has on air:
//   - a feed with nothing on air yet.
//   - the latest of several sets replacing the ones before it, with the art named beside its
//     title.
//   - what is on air taken only once.
//   - sets from many goroutines while the player takes them.
func TestLiveFeed(t *testing.T) {
	t.Parallel()

	var feed LiveFeed

	_, fresh := feed.Take()
	assert.False(t, fresh, "nothing came yet")

	feed.Set(OnAir{Title: "Air - Kelly Watch the Stars", Art: ""})
	feed.Set(OnAir{Title: "Air - La Femme d'Argent", Art: "https://example.com/moon-safari.jpg"})

	now, fresh := feed.Take()
	assert.True(t, fresh)
	assert.Equal(t, OnAir{Title: "Air - La Femme d'Argent", Art: "https://example.com/moon-safari.jpg"}, now,
		"the latest wins")

	now, fresh = feed.Take()
	assert.False(t, fresh, "what is on air is taken once")
	assert.Equal(t, "Air - La Femme d'Argent", now.Title)

	var readers sync.WaitGroup

	for i := range 8 {
		readers.Go(func() { feed.Set(OnAir{Title: strconv.Itoa(i), Art: ""}) })
		readers.Go(func() { feed.Take() })
	}

	readers.Wait()
}
