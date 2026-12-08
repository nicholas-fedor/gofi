// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Lookup is the part of the favorites the marks ask.
type Lookup interface {
	// Is reports which of a set of keys are favorites.
	Is(ctx context.Context, keys []favorites.Key) (map[favorites.Key]bool, error)
	// CurrentIs reports whether a queue item is a favorite.
	CurrentIs(ctx context.Context, item *queue.Item) (bool, error)
}

// answerMsg delivers which of a set of keys are favorites.
type answerMsg struct {
	// err is why the favorites could not be asked, or nil.
	err error
	// found holds the keys that are favorites.
	found map[favorites.Key]bool
	// keys are the keys asked about.
	keys []favorites.Key
	// gen is the generation of the marks the keys were asked in.
	gen uint64
}

// playingMsg delivers whether the current item is a favorite.
type playingMsg struct {
	// err is why it could not be found out, or nil.
	err error
	// source is the key of the source of the item asked about.
	source string
	// ref is the Ref of the item asked about.
	ref string
	// gen is the generation of the marks the question was asked in.
	gen uint64
	// favorite reports whether the item is a favorite.
	favorite bool
}

// keptKeys is the most keys the marks keep before they forget the ones the views do not show.
const keptKeys = 4096

// Ask asks the favorites which of the keys the views show are favorites, for the keys not asked
// about in the current generation. A queued radio stream's key ([favorites.StreamKey]) is answered
// as its station.
//
// Parameters:
//   - lib: the favorites.
//   - wanted: the keys the views show, perhaps with some twice.
//   - run: runs the question outside the update loop.
//
// Returns:
//   - tea.Cmd: the question, which delivers its answer to Update, or nil when nothing is left to
//     ask.
func (m *Marks) Ask(lib Lookup, wanted []favorites.Key, run ask.Run) tea.Cmd {
	keys := m.unasked(wanted)
	if len(keys) == 0 {
		return nil
	}

	gen := m.gen

	return run(func(ctx context.Context) tea.Msg {
		found, err := lib.Is(ctx, keys)
		if err != nil {
			err = fmt.Errorf("find favorites: %w", err)
		}

		return answerMsg{err: err, found: found, keys: keys, gen: gen}
	})
}

// AskPlaying looks up whether the current item is a favorite, unless that was asked about it in
// the current generation. A radio stream is its station, as [favorites.Library.CurrentIs] finds it.
// A stream of no station the user added is no favorite. With nothing current, the mark clears.
//
// Parameters:
//   - lib: the favorites.
//   - st: the playback state, whose current item to ask about.
//   - run: runs the question outside the update loop.
//
// Returns:
//   - tea.Cmd: the question, which delivers its answer to Update, or nil.
func (m *Marks) AskPlaying(lib Lookup, st *playback.State, run ask.Run) tea.Cmd {
	item, ok := st.CurrentItem()
	if !ok {
		m.playing = playing{source: "", ref: "", gen: m.gen, asking: false, favorite: false}

		return nil
	}

	asked := &m.playing

	if asked.source == item.Source && asked.ref == item.Ref && (asked.gen == m.gen || asked.asking) {
		return nil
	}

	if asked.source != item.Source || asked.ref != item.Ref {
		asked.favorite = false
	}

	asked.source, asked.ref, asked.gen, asked.asking = item.Source, item.Ref, m.gen, true

	gen := m.gen

	return run(func(ctx context.Context) tea.Msg {
		msg := playingMsg{err: nil, source: item.Source, ref: item.Ref, gen: gen, favorite: false}

		favorite, err := lib.CurrentIs(ctx, &item)
		if err != nil {
			msg.err = fmt.Errorf("find favorites: %w", err)

			return msg
		}

		msg.favorite = favorite

		return msg
	})
}

// Update takes in the favorites' answers the marks asked for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was an answer of the marks'.
func (m *Marks) Update(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case answerMsg:
		m.land(&msg)
	case playingMsg:
		m.landPlaying(&msg)
	default:
		return false
	}

	return true
}

// land takes in the answer for a set of keys asked about in the current generation. A failed
// answer leaves its keys unasked, and the next load looks them up again.
//
// Parameters:
//   - msg: the answer.
func (m *Marks) land(msg *answerMsg) {
	if msg.gen != m.gen {
		return
	}

	if msg.err != nil {
		for _, key := range msg.keys {
			delete(m.asked, key)
		}

		return
	}

	for _, key := range msg.keys {
		m.set(key, msg.found[key])
	}
}

// landPlaying takes in whether the current item is a favorite.
//
// Parameters:
//   - msg: the answer.
func (m *Marks) landPlaying(msg *playingMsg) {
	if msg.gen != m.gen || msg.source != m.playing.source || msg.ref != m.playing.ref {
		return
	}

	m.playing.asking = false

	if msg.err == nil {
		m.playing.favorite = msg.favorite
	}
}

// unasked returns the keys the views show that were not asked about in the current generation,
// and marks them asked.
//
// Parameters:
//   - wanted: the keys the views show.
//
// Returns:
//   - []favorites.Key: the keys to look up, each once.
func (m *Marks) unasked(wanted []favorites.Key) []favorites.Key {
	if m.asked == nil {
		m.asked = map[favorites.Key]bool{}
	}

	var keys []favorites.Key

	for _, key := range wanted {
		if !m.asked[key] {
			m.asked[key] = true
			keys = append(keys, key)
		}
	}

	if len(m.asked) > keptKeys {
		m.keep(wanted)
	}

	return keys
}

// keep forgets every key but the ones the views show now. That bounds the size of the marks,
// whatever number of rows the user browses past. A forgotten key is asked about again once its
// row shows.
//
// Parameters:
//   - wanted: the keys the views show.
func (m *Marks) keep(wanted []favorites.Key) {
	asked, known := make(map[favorites.Key]bool, len(wanted)), make(map[favorites.Key]bool, len(wanted))

	for _, key := range wanted {
		asked[key] = true

		if favorite, ok := m.known[key]; ok {
			known[key] = favorite
		}
	}

	m.asked, m.known = asked, known
}
