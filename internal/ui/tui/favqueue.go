// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// streamMark returns the key the marks keep the answer for a queued radio stream under: its
// stream address in a station's place, which no station's ID takes, since an ID is digits alone.
//
// Parameters:
//   - rawURL: the stream address, as the queue item holds it.
//
// Returns:
//   - favorites.Key: the key.
func streamMark(rawURL string) favorites.Key {
	return favorites.Key{Source: radio.Name, Ref: rawURL, Kind: favorites.KindStation}
}

// queueFavorite reports whether a queue entry is a favorite, as the marks last answered: a radio
// stream as its station, and anything else as a track.
//
// Parameters:
//   - item: the entry's item.
//   - marks: the marks.
//
// Returns:
//   - bool: whether it is.
func queueFavorite(item *playback.Item, marks *favoriteMarks) bool {
	if item.Source == radio.Name {
		return marks.is(streamMark(item.Ref))
	}

	return marks.is(trackMark(item.Source, item.Ref))
}

// unavailable reports whether an entry's source found it cannot play, as the YouTube source
// reports a removed or private video, or plays it in part alone. It sends no request.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether the entry is known to be unavailable.
func (s *queueState) unavailable(item *playback.Item) bool {
	return s.gone != nil && s.gone(item.Source, item.Ref) != sources.Available
}

// queueKeys appends the keys of the tracks the queue holds while the Queue view shows. Its radio
// streams are left to askStreams, which finds their stations first.
//
// Parameters:
//   - keys: the keys so far.
//   - vw: the TUI state.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - []favorites.Key: keys with the queue's.
func queueKeys(keys []favorites.Key, vw *view, st *playback.State) []favorites.Key {
	if vw.tab != tabQueue {
		return keys
	}

	for i := range st.Queue {
		if item := &st.Queue[i].Item; item.Source != radio.Name {
			keys = append(keys, trackMark(item.Source, item.Ref))
		}
	}

	return keys
}

// askStreams asks which of the radio streams the queue holds are favorite stations, while the
// Queue view shows, for the streams not asked about in the current generation of the marks. Each
// stream is found among the stations the user added by its address, as the favorites find the
// current item, and a stream of no station the user added is no favorite.
//
// Parameters:
//   - lib: the favorites.
//
// Returns:
//   - tea.Cmd: the question, which delivers a marksMsg keyed by streamMark, or nil.
func (m *Model) askStreams(lib *favorites.Library) tea.Cmd {
	if m.view.tab != tabQueue {
		return nil
	}

	var wanted []favorites.Key

	for i := range m.state.Queue {
		if item := &m.state.Queue[i].Item; item.Source == radio.Name {
			wanted = append(wanted, streamMark(item.Ref))
		}
	}

	marks := &m.view.marks

	keys := marks.unasked(wanted)
	if len(keys) == 0 {
		return nil
	}

	gen := marks.gen

	return m.run(func(ctx context.Context) tea.Msg {
		found, err := streamFavorites(ctx, lib, keys)

		return marksMsg{err: err, found: found, keys: keys, gen: gen}
	})
}

// streamFavorites finds which of a set of radio streams are favorite stations.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - lib: the favorites.
//   - streams: the streams, by streamMark.
//
// Returns:
//   - map[favorites.Key]bool: true for each stream whose station is a favorite.
//   - error: the lookup failure.
func streamFavorites(
	ctx context.Context, lib *favorites.Library, streams []favorites.Key,
) (map[favorites.Key]bool, error) {
	byStation := make(map[favorites.Key]favorites.Key, len(streams))
	keys := make([]favorites.Key, 0, len(streams))

	for _, stream := range streams {
		item := stationItem("", stream.Ref, "", 0)

		fav, err := lib.Current(ctx, &item, favorites.KindStation)

		switch {
		case errors.Is(err, stations.ErrNotAdded):
			continue
		case err != nil:
			return nil, fmt.Errorf("find station: %w", err)
		default:
			byStation[stream] = fav.Key()
			keys = append(keys, fav.Key())
		}
	}

	answered, err := lib.Is(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("find favorites: %w", err)
	}

	found := make(map[favorites.Key]bool, len(byStation))
	for stream, station := range byStation {
		found[stream] = answered[station]
	}

	return found, nil
}
