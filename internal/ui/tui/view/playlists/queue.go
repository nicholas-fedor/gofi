// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Act hands the items that play a playlist to the controller, such as playing them or adding
// them to the queue.
type Act func(ctx context.Context, items []playback.Item) error

// LoadFrom loads the tracks of a playlist from its source and hands them to act, outside the
// update loop, under the source set's generation. The outcome comes back as the caller's own,
// through the Load dependency, which names the playlist when its tracks do not load.
//
// Parameters:
//   - src: the playlist's source.
//   - ref: the Ref of the playlist.
//   - act: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the source lists no playlists.
func (s *State) LoadFrom(src *Source, ref string, act Act) tea.Cmd {
	lister := src.Lists
	if lister == nil {
		return nil
	}

	_, gen := s.deps.Lineup.Generation()
	key, own, warm := src.Key, s.own(src), src.Warm

	return s.deps.Load(key, gen, func(ctx context.Context) ([]playback.Item, error) {
		return itemsOf(ctx, lister, warm, own, media.Origin{Source: key, Ref: ref})
	}, act)
}

// own returns gofi's own playlists when a source is them.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - Library: the playlists, or nil for another source or while gofi keeps none.
//
//nolint:ireturn // gofi's own playlists are read through the contract the view consumes.
func (s *State) own(src *Source) Library {
	if src.Key != source.PlaylistsKey {
		return nil
	}

	return s.deps.Library
}

// withPlaylist loads the tracks of the playlist under the cursor and hands them to act, outside
// the update loop.
//
// Parameters:
//   - act: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the view lists no source or the cursor is on no loaded
//     playlist.
func (s *State) withPlaylist(act Act) tea.Cmd {
	src, ok := s.sourceOf(s.key)
	if !ok {
		return nil
	}

	playlist, ok := s.playlists.Row(s.list.Cursor)
	if !ok {
		return nil
	}

	return s.LoadFrom(&src, playlist.Ref, act)
}

// addAll appends items to the queue.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to add.
//
// Returns:
//   - error: the controller's refusal.
func addAll(ctx context.Context, ctrl Controls, items []playback.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

// itemsOf loads the queue items that play a playlist: the entries of one of gofi's own playlists
// that can play, as [playlists.Library.Items] gives them, or another source's tracks as queueOf
// queues them, without the ones the source found cannot play.
//
// Parameters:
//   - ctx: bounds the requests.
//   - lister: the playlist's source.
//   - warm: knows which of the source's tracks cannot play, or is nil.
//   - own: gofi's own playlists when the playlist is one of them, or nil.
//   - from: the playlist, as its source's key and its Ref.
//
// Returns:
//   - []playback.Item: the items, in playlist order.
//   - error: the failure to load them.
func itemsOf(
	ctx context.Context, lister source.PlaylistBrowser, warm source.Warmer, own Library, from media.Origin,
) ([]playback.Item, error) {
	if own != nil && !library.BuiltIn(from.Ref) {
		id, err := library.ParseRef(from.Ref)
		if err != nil {
			return nil, fmt.Errorf("load playlist: %w", err)
		}

		items, _, err := own.Items(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("load playlist: %w", err)
		}

		return items, nil
	}

	tracks, err := lister.PlaylistTracks(ctx, from.Ref)
	if err != nil {
		return nil, fmt.Errorf("load playlist: %w", err)
	}

	if warm != nil {
		tracks = slices.DeleteFunc(tracks, func(track media.Track) bool { return warm.Unavailable(track.Ref) })
	}

	return queueOf(tracks, from), nil
}

// originOf returns the origin of the items a playlist's row queues.
//
// Parameters:
//   - playlist: the playlist's row.
//
// Returns:
//   - media.Origin: the key of the playlist's source and its Ref.
func originOf(playlist *media.Album) media.Origin {
	return media.Origin{Source: playlist.Source, Ref: playlist.Ref}
}

// playsFrom reports whether the current item plays from a playlist: it names the playlist as
// where it was queued from, as queueOf and gofi's own playlists queue it.
//
// Parameters:
//   - item: the current item, or the zero item.
//   - playlist: the playlist's row.
//
// Returns:
//   - bool: whether the item plays from the playlist.
func playsFrom(item *playback.Item, playlist *media.Album) bool {
	return item.From.Ref != "" && item.From == originOf(playlist)
}

// queueOf returns the queue items that play a playlist's tracks or videos, in playlist order.
// Each item keeps its own album, and names the playlist as where it is queued from, so the view
// and the playlist's detail mark the playlist and the entry the current item plays from. gofi's
// own playlists queue their entries as [playlists.Library.Entries] gives them, each under its own
// source and naming the playlist already.
//
// Parameters:
//   - tracks: the playlist's tracks.
//   - from: the playlist, as its source's key and its Ref.
//
// Returns:
//   - []playback.Item: one item per track.
func queueOf(tracks []media.Track, from media.Origin) []playback.Item {
	items := make([]playback.Item, 0, len(tracks))

	for i := range tracks {
		item := playback.ItemOf(tracks[i])

		item.From = from

		items = append(items, item)
	}

	return items
}
