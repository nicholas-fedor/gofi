// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakePlayer records what a detail's buttons ask of the controller, and fails with err.
type fakePlayer struct {
	// err fails every call when set.
	err error
	// calls are the calls, in order.
	calls []string
	// played are the items the last play asked for.
	played []string
}

// The fake plays as the controller does.
var _ Player[string] = (*fakePlayer)(nil)

// SetShuffle records the call, or fails.
//
// Parameters:
//   - _: unused.
//   - on: whether shuffle turns on.
//
// Returns:
//   - error: f.err.
func (f *fakePlayer) SetShuffle(_ context.Context, on bool) error {
	if on {
		f.calls = append(f.calls, "shuffle")
	}

	return f.err
}

// Play records the call and its items, or fails.
//
// Parameters:
//   - _: unused.
//   - items: the items.
//   - _: unused.
//
// Returns:
//   - error: f.err.
func (f *fakePlayer) Play(_ context.Context, items []string, _ int) error {
	f.calls = append(f.calls, "play")
	f.played = items

	return f.err
}

// callsIn returns what runs a controller call under a test's context, with its failure as the
// message.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(func(context.Context) error) tea.Cmd: runs a call.
func callsIn(t *testing.T) func(fn func(ctx context.Context) error) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// TestStart covers a button's controller calls in the calling goroutine: Play plays from the first
// item, and Shuffle turns shuffle on first.
func TestStart(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	require.NoError(t, Start(PlayZone{Shuffle: true}, player)(t.Context(), []string{"a", "b"}))
	assert.Equal(t, []string{"shuffle", "play"}, player.calls)
	assert.Equal(t, []string{"a", "b"}, player.played)
}

// TestPlay covers the Play and Shuffle buttons:
//   - the Play button plays the items from the first.
//   - the Shuffle button turns shuffle on first.
//   - a failure of either call.
//   - nothing to play without items.
func TestPlay(t *testing.T) {
	t.Parallel()

	runCall := callsIn(t)
	player := &fakePlayer{}

	assert.Nil(t, Play(PlayZone{Shuffle: false}, runCall, player, []string{"a", "b"})())
	assert.Equal(t, []string{"play"}, player.calls)
	assert.Equal(t, []string{"a", "b"}, player.played)

	shuffled := &fakePlayer{}
	assert.Nil(t, Play(PlayZone{Shuffle: true}, runCall, shuffled, []string{"a"})())
	assert.Equal(t, []string{"shuffle", "play"}, shuffled.calls)

	failing := &fakePlayer{err: errDetailGone}

	err, ok := Play(PlayZone{Shuffle: true}, runCall, failing, []string{"a"})().(error)
	require.True(t, ok)
	require.ErrorIs(t, err, errDetailGone)
	assert.Equal(t, []string{"shuffle"}, failing.calls, "a failed shuffle plays nothing")

	err, ok = Play(PlayZone{Shuffle: false}, runCall, failing, []string{"a"})().(error)
	require.True(t, ok)
	require.ErrorIs(t, err, errDetailGone)

	assert.Nil(t, Play(PlayZone{Shuffle: false}, runCall, player, nil), "nothing plays without items")
}
