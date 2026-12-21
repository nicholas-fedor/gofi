// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/source"

	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestEntries covers the entries a track's menu takes from a list. Those are Play, Play next, and
// Add to queue, with Add album after them where A adds the album. Play next has no key, and its
// message to the view is a [PlayNextMsg].
func TestEntries(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"Play", "Play next", "Add to queue"}, labelsOf(PlayEntries()))
	assert.Equal(t, []string{"Play", "Play next", "Add to queue", "Add album"}, labelsOf(TrackEntries()))
	assert.Equal(t, []string{keymap.Enter, "", keymap.Add, keymap.AddAlbum}, []string{
		TrackEntries()[0].Key, TrackEntries()[1].Key, TrackEntries()[2].Key, TrackEntries()[3].Key,
	})
	assert.Equal(t, PlayNextMsg{}, PlayEntries()[1].Ask)
}

// TestCollectionEntries covers the entries a collection's menu takes. Open and Add to queue press
// enter and a, and Play and Shuffle ask the view with the asks it gives.
func TestCollectionEntries(t *testing.T) {
	t.Parallel()

	entries := CollectionEntries("play", "shuffle")

	assert.Equal(t, []string{"Open", "Play", "Shuffle", "Add to queue"}, labelsOf(entries))
	assert.Equal(t, []string{keymap.Enter, "", "", keymap.Add}, []string{
		entries[0].Key, entries[1].Key, entries[2].Key, entries[3].Key,
	})
	assert.Equal(t, []any{nil, "play", "shuffle", nil}, []any{
		entries[0].Ask, entries[1].Ask, entries[2].Ask, entries[3].Ask,
	})
}

// TestPlayingMenu covers the menu of what plays, titled with the current item. Pause shows while it
// plays and Play while it is paused, then Stop unless it is stopped, then Sleep timer…, then Next
// and Previous, with Open Queue as its place.
//
// Sleep timer… opens the timer's choices in place, with Off while a timer is set, and with nothing
// current there is no menu.
func TestPlayingMenu(t *testing.T) {
	t.Parallel()

	item := queue.Item{Source: source.LocalKey, Ref: "/music/angel.flac", Title: "Angel"}
	st := playback.State{Queue: []queue.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying}

	own, row, ok := PlayingMenu(&st)
	require.True(t, ok)
	assert.Equal(t, "Angel", own.Title)
	assert.Equal(t, []string{"Pause", "Stop", "Sleep timer…", "Next", "Previous"}, labelsOf(own.Entries))
	assert.Equal(t, []string{keymap.Space, "", "", keymap.Next, keymap.Prev}, []string{
		own.Entries[0].Key, own.Entries[1].Key, own.Entries[2].Key, own.Entries[3].Key, own.Entries[4].Key,
	})
	assert.Equal(t, ask.StopMsg{}, own.Entries[1].Ask, "Stop asks the TUI, since no key stops")
	assert.Equal(t, []string{"Open Queue"}, labelsOf(own.Places))
	assert.Equal(t, TabQueue.Key(), own.Places[0].Key)
	assert.Equal(t, ItemRow(&item), row)

	sub, isSub := own.Entries[2].Ask.(menu.Sub)
	require.True(t, isSub, "Sleep timer… opens its choices in place")
	assert.Equal(t, "Sleep timer", sub.Title)
	assert.Equal(t, []string{"15 min", "30 min", "45 min", "1 h", "2 h", "End of track"}, labelsOf(sub.Entries))
	assert.Equal(t, ask.SleepMsg{Wait: 15 * time.Minute, TrackEnd: false}, sub.Entries[0].Ask)
	assert.Equal(t, ask.SleepMsg{Wait: 0, TrackEnd: true}, sub.Entries[5].Ask)

	st.Sleep = sleep.Timer{At: time.Time{}, TrackEnd: true}
	own, _, _ = PlayingMenu(&st)
	sub, _ = own.Entries[2].Ask.(menu.Sub)
	assert.Equal(t, "Off", labelsOf(sub.Entries)[6], "a set timer can be turned off")
	assert.Equal(t, ask.SleepMsg{Wait: 0, TrackEnd: false}, sub.Entries[6].Ask)

	st.Status = playback.StatusPaused
	own, _, _ = PlayingMenu(&st)
	assert.Equal(t, []string{"Play", "Stop", "Sleep timer…", "Next", "Previous"}, labelsOf(own.Entries))

	st.Status = playback.StatusStopped
	own, _, _ = PlayingMenu(&st)
	assert.Equal(t, []string{"Play", "Sleep timer…", "Next", "Previous"}, labelsOf(own.Entries), "a stopped item has no Stop")

	_, _, ok = PlayingMenu(&playback.State{})
	assert.False(t, ok, "nothing current")
}

// TestQueueEntries covers the entries a queue entry's menu takes from the queue's keys. Those are
// Play, Move up, Move down, and Remove, without Move up on the first entry or Move down on the
// last.
func TestQueueEntries(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"Play", "Move down", "Remove"}, labelsOf(QueueEntries(0, 3)))
	assert.Equal(t, []string{"Play", "Move up", "Move down", "Remove"}, labelsOf(QueueEntries(1, 3)))
	assert.Equal(t, []string{"Play", "Move up", "Remove"}, labelsOf(QueueEntries(2, 3)))
	assert.Equal(t, []string{"Play", "Remove"}, labelsOf(QueueEntries(0, 1)), "the only entry")
	assert.Equal(t, []string{keymap.Enter, keymap.MoveUp, keymap.MoveDown, keymap.Remove}, []string{
		QueueEntries(1, 3)[0].Key, QueueEntries(1, 3)[1].Key, QueueEntries(1, 3)[2].Key, QueueEntries(1, 3)[3].Key,
	})
}

// labelsOf returns the labels of a menu's entries.
//
// Parameters:
//   - items: the entries.
//
// Returns:
//   - []string: the labels.
func labelsOf(items []menu.ContextItem) []string {
	labels := make([]string, 0, len(items))
	for _, item := range items {
		labels = append(labels, item.Label)
	}

	return labels
}
