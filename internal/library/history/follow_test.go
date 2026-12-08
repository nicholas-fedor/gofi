// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// errSubscribe is a subscription that fails.
var errSubscribe = errors.New("controller closed")

// TestFollowSubscribeFails covers a follower whose subscription fails, which logs it and stops.
func TestFollowSubscribeFails(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	log := zerolog.New(&out)

	Follow(t.Context(), &fakeController{states: nil, err: errSubscribe}, &memory{}, &log)
	assert.Contains(t, out.String(), "could not follow the plays")
}

// TestFollowRecordFails covers a play the recorder fails to keep, which the follower logs and
// goes on from.
func TestFollowRecordFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer

		log := zerolog.New(&out)
		ctrl := &fakeController{states: make(chan playback.State), err: nil}
		rec := &memory{err: errRecord, plays: nil, mu: sync.Mutex{}}
		done := make(chan struct{})

		go func() {
			Follow(t.Context(), ctrl, rec, &log)
			close(done)
		}()

		p := &player{ctrl: ctrl, rec: rec, st: playback.State{Queue: []queue.Entry{entry(1, "Angel", 0)}}}
		p.open(1, 0, 0)
		p.play(31 * time.Second)

		close(ctrl.states)
		<-done

		assert.Equal(t, []string{"Angel"}, p.plays(), "a track of unknown length counts after 30 s")
		assert.Contains(t, out.String(), "could not record a play")
	})
}

// TestFollowLog covers the follower recording a play in the database through a log. It runs outside
// any bubble, which lets the database's own goroutines run as they do in gofi.
func TestFollowLog(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	log := zerolog.Nop()
	ctrl := &fakeController{states: make(chan playback.State), err: nil}
	done := make(chan struct{})

	go func() {
		Follow(t.Context(), ctrl, NewLog(db), &log)
		close(done)
	}()

	st := playback.State{
		Queue: []queue.Entry{entry(1, "Angel", 6*time.Minute)}, Current: 1, Status: playback.StatusPlaying,
	}

	// Each snapshot claims up to a second more than the wall time between them, within the seek
	// tolerance. That is enough for the play to count without a wait of 30 seconds.
	for range 31 {
		ctrl.states <- st

		st.Position += time.Second
		st.Version++

		time.Sleep(time.Millisecond)
	}

	ctrl.states <- st
	close(ctrl.states)
	<-done

	page, err := NewLog(db).List(t.Context(), catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Angel", page.Items[0].Title)
}
