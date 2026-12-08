// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resumetest

import (
	"bytes"
	"context"
	"testing"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// snapshot is a playback controller that delivers one snapshot, then closes.
type snapshot struct {
	// state is the snapshot.
	state playback.State
}

var _ playback.Subscriber = (*snapshot)(nil)

// Save stores a queue in the database as the saved queue, as [resume.Follow] saves the queue of
// a controller that shows it.
//
// The controller shows each of the queue's items once, in the queue's play order. Its current
// entry, position, volume, repeat and shuffle are the queue's. Save fails the test when the save
// fails.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - saved: the queue.
func Save(t *testing.T, db *store.Store, saved *queue.Saved) {
	t.Helper()

	// Each item's entry ID is its place among the queue's items, from 1. The saved items are
	// then in the same order.
	ids := make([]uint64, 0, len(saved.Items))

	var next uint64

	for range saved.Items {
		next++

		ids = append(ids, next)
	}

	state := playback.State{}

	state.Position, state.Volume = saved.Position, saved.Volume
	state.Repeat, state.Shuffle = saved.Repeat, saved.Shuffle
	state.Queue = make([]queue.Entry, 0, len(saved.Order))

	for _, index := range saved.Order {
		state.Queue = append(state.Queue, queue.Entry{Item: saved.Items[index], ID: ids[index]})
	}

	if saved.Current >= 0 && saved.Current < len(ids) {
		state.Current = ids[saved.Current]
	}

	var failures bytes.Buffer

	log := zerolog.New(&failures)
	resume.Follow(t.Context(), &snapshot{state: state}, db, &log)

	if failures.Len() > 0 {
		t.Fatalf("save the queue: %s", failures.String())
	}
}

// Subscribe delivers the snapshot, then closes the channel.
//
// Returns:
//   - <-chan playback.State: the snapshot.
//   - error: nil.
func (s *snapshot) Subscribe(context.Context) (<-chan playback.State, error) {
	states := make(chan playback.State, 1)
	states <- s.state

	close(states)

	return states, nil
}
