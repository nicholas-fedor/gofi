// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestKeeper covers the keeper of the history for the commands and the follower of the plays:
// a recorded play and a clear each tell of themselves once, and a failed change tells nothing.
func TestKeeper(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	told := 0
	plays := NewKeeper(NewLog(db), func() { told++ })

	require.NoError(t, plays.Record(ctx, &Heard{
		Started: time.Now(), StreamTitle: "", Item: entry(1, "Angel", 0).Item, Heard: 30 * time.Second,
	}))

	cleared, err := plays.Clear(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, cleared)
	assert.Equal(t, 2, told)

	require.NoError(t, db.Close())

	_, err = plays.Clear(ctx)
	require.Error(t, err)
	assert.Equal(t, 2, told, "a refused change tells nothing")
}
