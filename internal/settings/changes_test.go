// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pending reports whether a change is waiting on ch, without waiting for one.
//
// Parameters:
//   - ch: the channel from Changes.
//
// Returns:
//   - bool: whether a value was waiting.
func pending(ch <-chan struct{}) bool {
	select {
	case _, ok := <-ch:
		return ok
	default:
		return false
	}
}

// TestChanges covers:
//   - every watcher hearing each kind of change: Set, Reset and Import.
//   - several changes before a read collapsing into one.
//   - a failed Set telling nobody.
//   - a watcher's channel closing once its context ends while the others still hear changes.
func TestChanges(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	first, second := s.Changes(ctx), s.Changes(ctx)
	assert.False(t, pending(first), "nothing changed yet")

	_, err := s.Set(ctx, "audio.level", []string{"7"})
	require.NoError(t, err)
	assert.True(t, pending(first))
	assert.True(t, pending(second))

	_, err = s.Set(ctx, "audio.level", []string{"8"})
	require.NoError(t, err)
	require.NoError(t, s.Reset(ctx, "audio.level"))
	assert.True(t, pending(first))
	assert.False(t, pending(first), "changes made while a watcher was busy collapse into one")
	assert.True(t, pending(second))

	_, err = s.Set(ctx, "audio.level", []string{"loud"})
	require.ErrorIs(t, err, ErrInvalidValue)
	assert.False(t, pending(first), "a failed change tells nobody")

	_, err = s.Import(ctx, strings.NewReader("[audio]\nlevel = 3\n"))
	require.NoError(t, err)
	assert.True(t, pending(first))
	assert.True(t, pending(second))
}

// TestChangesClose covers a watcher's channel closing once its context ends, which leaves the list
// of watchers. Another watcher still hears changes.
func TestChangesClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s, _ := newSettings(t)

		watchCtx, stop := context.WithCancel(t.Context())
		closing, staying := s.Changes(watchCtx), s.Changes(t.Context())

		stop()
		synctest.Wait()

		_, ok := <-closing
		assert.False(t, ok, "the channel closes when its context ends")

		_, err := s.Set(t.Context(), "audio.level", []string{"7"})
		require.NoError(t, err)
		assert.True(t, pending(staying))

		s.mu.Lock()
		assert.Len(t, s.watchers, 1)
		s.mu.Unlock()
	})
}

// TestChangesKeyed covers a watcher that names keys hearing only of changes to those keys, a reset
// of every setting included. A watcher without keys hears of every change.
func TestChangesKeyed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	level, every := s.Changes(ctx, "audio.level", "audio.rate"), s.Changes(ctx)

	_, err := s.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)
	assert.False(t, pending(level), "a change to another setting is not heard")
	assert.True(t, pending(every))

	_, err = s.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}, "audio.rate": {"48000"}})
	require.NoError(t, err)
	assert.True(t, pending(level), "one of several changed settings is enough")
	assert.True(t, pending(every))

	require.NoError(t, s.Reset(ctx, ""))
	assert.True(t, pending(level), "a reset of every setting is heard")
	assert.True(t, pending(every))
}
