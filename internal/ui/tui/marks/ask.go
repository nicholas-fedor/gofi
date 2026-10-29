// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Lookup is the part of the favorites the marks ask.
type Lookup interface {
	// Is reports which of a set of keys are favorites.
	Is(ctx context.Context, keys []favorites.Key) (map[favorites.Key]bool, error)
	// Current returns the favorite of a queue item of a kind.
	Current(ctx context.Context, item *playback.Item, kind favorites.Kind) (favorites.Favorite, error)
	// Streams reports which of a set of radio streams, by their addresses, are favorite stations.
	Streams(ctx context.Context, urls []string) (map[string]bool, error)
}

// Run turns work into a command that runs outside the update loop.
type Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd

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

// Ask asks the favorites which of the keys the views hold are favorites, for the keys not asked
// about in the current generation.
//
// Parameters:
//   - lib: the favorites.
//   - wanted: the keys the views hold, perhaps with some twice.
//   - run: runs the question outside the update loop.
//
// Returns:
//   - tea.Cmd: the question, which delivers its answer to Update, or nil when nothing is left to
//     ask.
func (m *Marks) Ask(lib Lookup, wanted []favorites.Key, run Run) tea.Cmd {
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

// AskPlaying asks whether the current item is a favorite, unless that was asked about it in the
// current generation. A radio stream is its station, as [favorites.Library.Current] finds it,
// and a stream of no station the user added is no favorite. With nothing current, the mark
// clears.
//
// Parameters:
//   - lib: the favorites.
//   - st: the playback state, whose current item to ask about.
//   - run: runs the question outside the update loop.
//
// Returns:
//   - tea.Cmd: the question, which delivers its answer to Update, or nil.
func (m *Marks) AskPlaying(lib Lookup, st *playback.State, run Run) tea.Cmd {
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

		fav, err := lib.Current(ctx, &item, favorites.KindTrack)
		if err != nil {
			// An item gofi keeps no favorite of, such as a stream of no station, is none.
			return msg
		}

		found, err := lib.Is(ctx, []favorites.Key{fav.Key()})
		if err != nil {
			msg.err = fmt.Errorf("find favorites: %w", err)

			return msg
		}

		msg.favorite = found[fav.Key()]

		return msg
	})
}

// AskStreams asks which of the queued radio streams are favorite stations, for the streams not
// asked about in the current generation. Each answer lands under [Stream]'s key.
//
// Parameters:
//   - lib: the favorites.
//   - urls: the addresses of the queued streams.
//   - run: runs the question outside the update loop.
//
// Returns:
//   - tea.Cmd: the question, which delivers its answer to Update, or nil when nothing is left to
//     ask.
func (m *Marks) AskStreams(lib Lookup, urls []string, run Run) tea.Cmd {
	wanted := make([]favorites.Key, 0, len(urls))
	for _, rawURL := range urls {
		wanted = append(wanted, favorites.StreamKey(rawURL))
	}

	keys := m.unasked(wanted)
	if len(keys) == 0 {
		return nil
	}

	gen := m.gen

	return run(func(ctx context.Context) tea.Msg {
		asked := make([]string, 0, len(keys))
		for _, key := range keys {
			asked = append(asked, key.Ref)
		}

		byURL, err := lib.Streams(ctx, asked)

		found := make(map[favorites.Key]bool, len(byURL))
		for rawURL, favorite := range byURL {
			found[favorites.StreamKey(rawURL)] = favorite
		}

		return answerMsg{err: err, found: found, keys: keys, gen: gen}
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
// answer leaves its keys unasked, so the next load asks about them again.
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
		m.Set(key, msg.found[key])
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

// unasked returns the keys of wanted not asked about in the current generation, and marks them
// asked.
//
// Parameters:
//   - wanted: the keys the views show.
//
// Returns:
//   - []favorites.Key: the keys to ask about, each once.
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

	return keys
}
