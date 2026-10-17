// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestQueueState covers the Queue board's state: eighteen entries whose IDs differ from their
// positions, Dissolved Girl playing, and the favorites among the entries.
func TestQueueState(t *testing.T) {
	t.Parallel()

	st := QueueState()

	require.Len(t, st.Queue, 18)
	assert.Equal(t, QueuePlaying, st.Index())
	assert.Equal(t, "Dissolved Girl", st.Queue[QueuePlaying].Item.Title)
	assert.Equal(t, "Black Milk", st.Queue[QueueCursor].Item.Title)
	assert.Equal(t, uint64(QueueFirstID), st.Queue[0].ID)
	assert.Equal(t, ServerKey, st.Queue[0].Item.Source)

	titles := make([]string, 0, len(st.Queue))
	for _, entry := range st.Queue {
		titles = append(titles, entry.Item.Title)
	}

	assert.Subset(t, titles, QueueFavorites)
}
