// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TracksMsg delivers the tracks of the playlist the detail asked for, or why they could not be
// loaded.
type TracksMsg struct {
	// Err is why the tracks could not be loaded, or nil.
	Err error
	// Key is the key of the playlist's source, for the source's status.
	Key string
	// Ref is the Ref of the playlist.
	Ref string
	// Tracks are the playlist's tracks.
	Tracks []catalog.Track
	// Entries are the entries of one of gofi's own playlists, one per track, or nil.
	Entries []playlists.Entry
	// Favorites are the favorites of the Favorites detail, one per track, or nil.
	Favorites []favorites.Favorite
	// Plays are the plays of the Recently played detail, one per track, or none.
	Plays library.Plays
	// Gen is the generation the tracks were asked for in.
	Gen uint64
}

// Land stores the tracks of the open playlist and names the sources of the rows of gofi's own
// lists.
//
// An answer for another playlist, or from an older generation, is dropped. An answer that failed
// leaves the detail with no tracks.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
//
// Returns:
//   - bool: whether the answer belonged to the open playlist and its generation, so the caller
//     reports it as the source's status.
func (d *Detail) Land(msg *TracksMsg) bool {
	if msg.Gen != d.list.Gen || msg.Key != d.album.Source || msg.Ref != d.album.Ref {
		return false
	}

	d.list.Land(msg.Tracks, msg.Err)

	d.entries = slices.Clone(msg.Entries)
	d.favorites = slices.Clone(msg.Favorites)
	d.plays = library.Plays{Plays: slices.Clone(msg.Plays.Plays), Found: slices.Clone(msg.Plays.Found)}

	if msg.Err != nil {
		return true
	}

	switch {
	case d.entries != nil:
		d.origins = entryOrigins(d.entries, d.sourceName)
	case d.builtin() == library.FavoritesRef:
		d.origins = favoriteOrigins(d.favorites, d.sourceName)
	case d.builtin() == library.RecentRef:
		d.origins = playOrigins(&d.plays, d.sourceName)
	default:
		// The other playlists' tracks all play from the playlist's source.
	}

	return true
}

// Refresh asks again for the rows of a detail of gofi's own lists in a generation.
//
// It keeps the rows it shows until the answer lands, which keeps the cursor in range.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer must carry to land.
//   - rows: where the source the detail opened on keeps its rows.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg, or nil for another source's playlist.
func (d *Detail) Refresh(ctx context.Context, gen uint64, rows *Rows) tea.Cmd {
	d.list.Gen = gen

	if rows.Builtins != nil && library.BuiltIn(d.album.Ref) {
		return loadBuiltin(ctx, gen, rows.Builtins, &d.album)
	}

	if rows.Own != nil {
		return loadEntries(ctx, gen, rows.Own, &d.album)
	}

	return nil
}

// Reload asks for the detail's rows in a generation, and shows its loading row until they land.
//
// These are the rows of Favorites or Recently played, or the entries of one of gofi's own
// playlists, each with whether it can still play. For another source, they are its tracks.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer must carry to land.
//   - rows: where the source the detail opened on keeps its rows.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg.
func (d *Detail) Reload(ctx context.Context, gen uint64, rows *Rows) tea.Cmd {
	if rows.Builtins != nil && library.BuiltIn(d.album.Ref) {
		d.start(gen)

		return loadBuiltin(ctx, gen, rows.Builtins, &d.album)
	}

	if rows.Own != nil {
		d.start(gen)

		return loadEntries(ctx, gen, rows.Own, &d.album)
	}

	return d.load(ctx, gen, rows.Lists.PlaylistTracks)
}

// addAlbum appends every track of the playlist that can play to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded or none can play.
func (d *Detail) addAlbum() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	items, ctrl := d.queue(), d.ctrl
	if len(items) == 0 {
		return nil
	}

	return d.call(func(ctx context.Context) error { return AddAll(ctx, ctrl, items) })
}

// addTrack appends the track under the cursor to the queue, unless it is an entry of one of
// gofi's own playlists that can no longer play, or a track its source found cannot play.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (d *Detail) addTrack() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	if library.IsGone(d.gone, &d.list.Tracks[d.list.Pos.Cursor]) {
		return nil
	}

	item, ok := d.openList().Item(d.list.Pos.Cursor)
	if !ok {
		return nil
	}

	ctrl := d.ctrl

	return d.call(func(ctx context.Context) error { return AddAll(ctx, ctrl, []queue.Item{item}) })
}

// load asks for the playlist's tracks in a generation.
//
// It drops the tracks loaded so far, so the detail shows its loading row until the answer lands.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer must carry to land.
//   - loader: lists the tracks of a playlist of the playlist's source.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg.
func (d *Detail) load(ctx context.Context, gen uint64, loader tracksLoader) tea.Cmd {
	d.start(gen)

	return loadTracks(ctx, gen, loader, &d.album)
}

// openList returns the list the detail shows, which says what each of its rows queues.
//
// Returns:
//   - *library.OpenList: the list, over the detail's rows as they are now.
func (d *Detail) openList() *library.OpenList {
	return &library.OpenList{
		Origin: library.OriginOf(&d.album), Gone: d.gone, Ref: d.builtin(), Tracks: d.list.Tracks,
		Entries: d.entries, Favorites: d.favorites, Played: d.plays,
	}
}

// play replaces the queue with the playlist and plays it from the track under the cursor.
//
// A gofi playlist's detail queues the entries that can still play, from the one under the cursor
// or the first after it that can. Another playlist's detail leaves out the tracks its source
// found cannot play the same way, so playing it runs nothing for them. Enter on a SoundCloud
// track that does not play in full plays nothing.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded, or when no entry from the
//     cursor on can play.
func (d *Detail) play() tea.Cmd {
	if len(d.list.Tracks) == 0 || d.heldBack() {
		return nil
	}

	items, start := d.openList().Queue(d.list.Pos.Cursor)
	if start >= len(items) {
		return nil
	}

	ctrl := d.ctrl

	return d.call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// queue returns the queue items that play the detail's tracks.
//
// For a playlist, they are the tracks its source does not know to be unavailable, as
// [queue.OfList] makes them. For one of gofi's own playlists, they are the entries that can still
// play, as they are. For Favorites or Recently played, they are the tracks that can play.
//
// Returns:
//   - []queue.Item: the items, in order.
func (d *Detail) queue() []queue.Item {
	items, _ := d.openList().Queue(0)

	return items
}

// AddAll appends items to the queue.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to add.
//
// Returns:
//   - error: the controller's refusal.
func AddAll(ctx context.Context, ctrl view.Player, items []queue.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

// loadTracks returns the command that loads the tracks of a playlist.
//
// The command holds copies of everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - loader: lists the tracks of a playlist of the playlist's source.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg.
func loadTracks(ctx context.Context, gen uint64, loader tracksLoader, playlist *catalog.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		tracks, err := loader(ctx, ref)
		if err != nil {
			msg.Err = fmt.Errorf("load album: %w", err)

			return msg
		}

		msg.Tracks = tracks

		return msg
	}
}

// loadEntries returns the command that loads every entry of one of gofi's own playlists for its
// detail, each with whether it can still play, as [playlists.Library.Entries] reads them.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lib: gofi's own playlists.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg with the entries.
func loadEntries(ctx context.Context, gen uint64, lib Library, playlist *catalog.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		id, err := library.ParseRef(ref)
		if err == nil {
			var page catalog.Page[playlists.Entry]

			page, err = lib.Entries(ctx, id, catalog.ListQuery{Offset: 0, Limit: 0})
			msg.Entries = page.Items
		}

		if err != nil {
			msg.Err = fmt.Errorf("load playlist: %w", err)
			msg.Entries = nil

			return msg
		}

		msg.Tracks = make([]catalog.Track, 0, len(msg.Entries))
		for i := range msg.Entries {
			msg.Tracks = append(msg.Tracks, library.Track(&msg.Entries[i].Item))
		}

		return msg
	}
}

// loadBuiltin returns the command that loads Favorites or Recently played for its detail.
//
// It loads every favorite or every play, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lists: gofi's own lists.
//   - playlist: the list's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a TracksMsg with the favorites or the plays.
func loadBuiltin(ctx context.Context, gen uint64, lists Builtins, playlist *catalog.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		var err error

		if ref == library.FavoritesRef {
			msg.Favorites, err = lists.Favorites(ctx)
			for i := range msg.Favorites {
				msg.Tracks = append(msg.Tracks, msg.Favorites[i].AsTrack())
			}
		} else {
			msg.Plays, err = lists.Recent(ctx)
			for i := range msg.Plays.Plays {
				msg.Tracks = append(msg.Tracks, library.PlayTrack(&msg.Plays.Plays[i]))
			}
		}

		if err != nil {
			failed := emptyTracks(key, ref, gen)

			failed.Err = err

			return failed
		}

		return msg
	}
}

// emptyTracks returns the answer for a playlist's tracks that holds none yet.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - ref: the Ref of the playlist.
//   - gen: the generation the tracks were asked for in.
//
// Returns:
//   - TracksMsg: the answer.
func emptyTracks(key, ref string, gen uint64) TracksMsg {
	return TracksMsg{
		Err: nil, Key: key, Ref: ref, Tracks: nil, Entries: nil, Favorites: nil,
		Plays: library.Plays{Plays: nil, Found: nil}, Gen: gen,
	}
}
