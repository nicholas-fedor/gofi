// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/view"
)

// Act hands the items that play a playlist to the controller, such as playing them or adding
// them to the queue.
type Act func(ctx context.Context, items []playback.Item) error

// LoadFrom loads the tracks of a playlist from its source and hands them to act. It runs outside
// the update loop, under the lineup's generation. The outcome comes back as the caller's own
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

	_, gen := s.rt.Lineup.Generation()
	key, own, warm := src.Key, s.own(src), src.Warm

	return s.deps.Load(key, gen, func(ctx context.Context) ([]playback.Item, error) {
		return library.PlaylistItems(ctx, lister, warm, own, catalog.Origin{Source: key, Ref: ref})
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

// builtins returns gofi's built-in lists when src is gofi's own playlists, which list them.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - Builtins: the built-in lists, or nil for another source or while gofi keeps none.
//
//nolint:ireturn // Another source must reach the caller as a nil interface.
func (s *State) builtins(src *Source) Builtins {
	if src.Key != source.PlaylistsKey {
		return nil
	}

	return s.deps.Builtins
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

	playlist, ok := s.playlists.Focused()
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
func addAll(ctx context.Context, ctrl view.Player, items []playback.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

// originOf returns the origin of the items a playlist's row queues.
//
// Parameters:
//   - playlist: the playlist's row.
//
// Returns:
//   - catalog.Origin: the key of the playlist's source and its Ref.
func originOf(playlist *catalog.Album) catalog.Origin {
	return catalog.Origin{Source: playlist.Source, Ref: playlist.Ref}
}
