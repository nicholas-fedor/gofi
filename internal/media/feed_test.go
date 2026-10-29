// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLiveFeed covers a feed's titles:
//   - a feed with no title yet.
//   - the latest of several titles winning.
//   - a title taken only once.
//   - titles set from many goroutines while the player takes them.
func TestLiveFeed(t *testing.T) {
	t.Parallel()

	var feed LiveFeed

	_, fresh := feed.Title()
	assert.False(t, fresh, "no title came yet")

	feed.SetTitle("Air - Kelly Watch the Stars")
	feed.SetTitle("Air - La Femme d'Argent")

	title, fresh := feed.Title()
	assert.True(t, fresh)
	assert.Equal(t, "Air - La Femme d'Argent", title, "the latest title wins")

	title, fresh = feed.Title()
	assert.False(t, fresh, "a title is taken once")
	assert.Equal(t, "Air - La Femme d'Argent", title)

	var readers sync.WaitGroup

	for i := range 8 {
		readers.Go(func() { feed.SetTitle(strconv.Itoa(i)) })
		readers.Go(func() { feed.Title() })
	}

	readers.Wait()
}
