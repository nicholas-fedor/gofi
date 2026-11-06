// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"context"
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStored covers the news of a stored cover: every caller hears of it, covers stored before
// the caller took the news are told of once, and the channel closes once the caller's context
// ends.
func TestStored(t *testing.T) {
	t.Parallel()

	c, err := New(Options{Dir: t.TempDir(), Budget: 0, MissTTL: 0, Timeout: 0})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	first, second := c.Stored(ctx), c.Stored(t.Context())

	cover := image.NewRGBA(image.Rect(0, 0, 4, 4))

	c.keep("one", cover)
	c.keep("two", cover)

	for _, stored := range []<-chan struct{}{first, second} {
		_, ok := <-stored
		require.True(t, ok)

		select {
		case <-stored:
			require.Fail(t, "two covers stored meanwhile are told of once")
		default:
		}
	}

	cancel()

	_, open := <-first
	assert.False(t, open, "the channel closes once the context ends")

	c.mu.Lock()
	assert.Len(t, c.watchers, 1, "the ended subscription is gone")
	c.mu.Unlock()
}
