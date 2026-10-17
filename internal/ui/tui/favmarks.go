// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// favoriteMarks is which of the rows the views show are favorites, as the favorites answered for
// them, and whether the current item is one, so the views and the player mark them. The answers
// stay while the favorites change, until the answers asked for after the change replace them.
type favoriteMarks struct {
	// known holds the answered keys: true for a favorite, false for a row that is not one.
	known map[favorites.Key]bool
	// asked holds the keys asked about in the current generation, answered or not.
	asked map[favorites.Key]bool
	// playing is what the current item was last found to be.
	playing playingMark
	// gen counts the changes to the favorites, so an answer asked for before one is dropped.
	gen uint64
}

// playingMark is whether the current item is a favorite.
type playingMark struct {
	// source is the key of the source of the item asked about.
	source string
	// ref is the Ref of the item asked about.
	ref string
	// gen is the generation of the marks the question was asked in.
	gen uint64
	// asking reports whether the question is in flight.
	asking bool
	// favorite reports whether the item is a favorite, as last answered.
	favorite bool
}

// marksMsg delivers which of a set of keys are favorites.
type marksMsg struct {
	// err is why the favorites could not be asked, or nil.
	err error
	// found holds the keys that are favorites.
	found map[favorites.Key]bool
	// keys are the keys asked about.
	keys []favorites.Key
	// gen is the generation of the marks the keys were asked in.
	gen uint64
}

// playingMarkMsg delivers whether the current item is a favorite.
type playingMarkMsg struct {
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

// trackMark returns the favorite key of a track.
//
// Parameters:
//   - source: the key of the track's source.
//   - ref: the track's Ref.
//
// Returns:
//   - favorites.Key: the key.
func trackMark(source, ref string) favorites.Key {
	return favorites.Key{Source: source, Ref: ref, Kind: favorites.KindTrack}
}

// albumMark returns the favorite key of an album.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - favorites.Key: the key.
func albumMark(album *sources.Album) favorites.Key {
	return favorites.Key{Source: album.Source, Ref: album.Ref, Kind: favorites.KindAlbum}
}

// artistMark returns the favorite key of an artist.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - favorites.Key: the key.
func artistMark(artist *sources.Artist) favorites.Key {
	return favorites.Key{Source: artist.Source, Ref: artist.Ref, Kind: favorites.KindArtist}
}

// stationMark returns the favorite key of a station the user added.
//
// Parameters:
//   - id: the station's ID.
//
// Returns:
//   - favorites.Key: the key.
func stationMark(id int64) favorites.Key {
	return favorites.Key{Source: sources.RadioKey, Ref: strconv.FormatInt(id, 10), Kind: favorites.KindStation}
}

// changed starts a new generation after the favorites changed: every key is asked about again,
// and the current item too, while the answers so far keep showing.
func (f *favoriteMarks) changed() {
	f.gen++

	f.asked = nil
	f.playing.asking = false
}

// is reports whether a key is a favorite, as last answered.
//
// Parameters:
//   - key: the key.
//
// Returns:
//   - bool: whether it is, false while it was never answered.
func (f *favoriteMarks) is(key favorites.Key) bool {
	return f.known[key]
}

// land takes in the answer for a set of keys asked about in the current generation. A failed
// answer leaves its keys unasked, so the next load asks about them again.
//
// Parameters:
//   - msg: the answer.
func (f *favoriteMarks) land(msg *marksMsg) {
	if msg.gen != f.gen {
		return
	}

	if msg.err != nil {
		for _, key := range msg.keys {
			delete(f.asked, key)
		}

		return
	}

	for _, key := range msg.keys {
		f.set(key, msg.found[key])
	}
}

// landPlaying takes in whether the current item is a favorite.
//
// Parameters:
//   - msg: the answer.
func (f *favoriteMarks) landPlaying(msg *playingMarkMsg) {
	if msg.gen != f.gen || msg.source != f.playing.source || msg.ref != f.playing.ref {
		return
	}

	f.playing.asking = false

	if msg.err == nil {
		f.playing.favorite = msg.favorite
	}
}

// playingIs reports whether an item is the current item and a favorite, which marks the player.
//
// Parameters:
//   - item: the current item.
//
// Returns:
//   - bool: whether the item was last found to be a favorite.
func (f *favoriteMarks) playingIs(item *playback.Item) bool {
	return f.playing.favorite && f.playing.source == item.Source && f.playing.ref == item.Ref
}

// playingMark returns the mark that follows the player's title: the favorite's mark while the
// current item of a playback state is a favorite.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - string: [style.GlyphFavorite], or "" while nothing is current or the current item is no
//     favorite.
func (f *favoriteMarks) playingMark(st *playback.State) string {
	if item, ok := st.CurrentItem(); ok && f.playingIs(&item) {
		return style.GlyphFavorite
	}

	return ""
}

// set records what a key now is, as a change the TUI made says, ahead of the answers that follow
// the change.
//
// Parameters:
//   - key: the key.
//   - favorite: whether it is a favorite now.
func (f *favoriteMarks) set(key favorites.Key, favorite bool) {
	if f.known == nil {
		f.known = map[favorites.Key]bool{}
	}

	f.known[key] = favorite
}

// track reports whether a track is a favorite.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f *favoriteMarks) track(track *sources.Track) bool {
	return f.is(trackMark(track.Source, track.Ref))
}

// unasked returns the keys of wanted not asked about in the current generation, and marks them
// asked.
//
// Parameters:
//   - wanted: the keys the views show.
//
// Returns:
//   - []favorites.Key: the keys to ask about, each once.
func (f *favoriteMarks) unasked(wanted []favorites.Key) []favorites.Key {
	if f.asked == nil {
		f.asked = map[favorites.Key]bool{}
	}

	var keys []favorites.Key

	for _, key := range wanted {
		if !f.asked[key] {
			f.asked[key] = true
			keys = append(keys, key)
		}
	}

	return keys
}

// askPlaying asks whether the current item is a favorite, unless that was asked about it in the
// current generation of the marks. A radio stream is its station, as [favorites.Library.Current]
// finds it, and a stream of no station the user added is no favorite.
//
// Parameters:
//   - lib: the favorites.
//
// Returns:
//   - tea.Cmd: the question, or nil.
func (m *Model) askPlaying(lib *favorites.Library) tea.Cmd {
	marks := &m.view.marks

	item, ok := m.state.CurrentItem()
	if !ok {
		marks.playing = playingMark{source: "", ref: "", gen: marks.gen, asking: false, favorite: false}

		return nil
	}

	asked := &marks.playing

	if asked.source == item.Source && asked.ref == item.Ref && (asked.gen == marks.gen || asked.asking) {
		return nil
	}

	if asked.source != item.Source || asked.ref != item.Ref {
		asked.favorite = false
	}

	asked.source, asked.ref, asked.gen, asked.asking = item.Source, item.Ref, marks.gen, true

	gen := marks.gen

	return m.run(func(ctx context.Context) tea.Msg {
		msg := playingMarkMsg{err: nil, source: item.Source, ref: item.Ref, gen: gen, favorite: false}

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

// loadMarks asks the favorites which of the rows the views hold are, for the rows not asked
// about yet, whether the current item is one when that was not asked yet, and which of the
// queued radio streams are.
//
// Returns:
//   - tea.Cmd: the questions, or nil when gofi keeps no favorites or nothing is left to ask.
func (m *Model) loadMarks() tea.Cmd {
	lib := m.opts.Favorites
	if lib == nil {
		return nil
	}

	marks := &m.view.marks

	var cmds []tea.Cmd

	if keys := marks.unasked(m.wantedMarks()); len(keys) > 0 {
		gen := marks.gen

		cmds = append(cmds, m.run(func(ctx context.Context) tea.Msg {
			found, err := lib.Is(ctx, keys)
			if err != nil {
				err = fmt.Errorf("find favorites: %w", err)
			}

			return marksMsg{err: err, found: found, keys: keys, gen: gen}
		}))
	}

	return tea.Batch(append(cmds, m.askPlaying(lib), m.askStreams(lib))...)
}

// wantedMarks returns the keys of the rows the views hold that show a favorite's mark: the
// Albums tab's albums, the album detail's album and tracks, the Tracks view's tracks, the Artists
// view's artists, albums and tracks, the tracks of a playlist's detail, the Queue view's tracks,
// and the Search view's albums and tracks.
//
// Returns:
//   - []favorites.Key: the keys, perhaps with some twice.
func (m *Model) wantedMarks() []favorites.Key {
	vw := &m.view

	var keys []favorites.Key

	for album := range vw.shelf.albums.All() {
		keys = append(keys, albumMark(&album))
	}

	keys = detailKeys(keys, vw.shelf.detail)
	keys = detailKeys(keys, vw.lists.shelf.detail)

	for track := range vw.tracks.Tracks() {
		keys = append(keys, trackMark(track.Source, track.Ref))
	}

	keys = vw.searchKeys(queueKeys(keys, vw, &m.state))

	return artistsFavoriteKeys(keys, vw.artists)
}

// detailKeys appends the keys of an album or playlist detail: the album's own and its tracks'.
//
// Parameters:
//   - keys: the keys so far.
//   - detail: the detail, or nil.
//
// Returns:
//   - []favorites.Key: keys with the detail's.
func detailKeys(keys []favorites.Key, detail *albumDetailState) []favorites.Key {
	if detail == nil {
		return keys
	}

	if !detail.playlist {
		keys = append(keys, albumMark(&detail.album))
	}

	for i := range detail.tracks {
		keys = append(keys, trackMark(detail.tracks[i].Source, detail.tracks[i].Ref))
	}

	return keys
}
