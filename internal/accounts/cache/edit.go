// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// editor changes a source's playlists through the editor behind a cache. After each change it
// drops the cache's playlist listings and playlist tracks, which the change can make stale. It
// drops them after a failed change too, since a change that failed partway may still have changed
// the playlist.
type editor struct {
	// next changes the playlists.
	next source.PlaylistEditor
	// cache is the cache whose playlist answers each change drops.
	cache *browser
}

// The cache's editor changes the playlists behind it.
var _ source.PlaylistEditor = (*editor)(nil)

// AddToPlaylist adds tracks to a playlist, as [source.PlaylistEditor.AddToPlaylist] does.
//
// Parameters:
//   - ctx: bounds the change.
//   - playlist: the playlist's Ref.
//   - tracks: the tracks' Refs.
//
// Returns:
//   - error: the editor's failure.
func (e *editor) AddToPlaylist(ctx context.Context, playlist string, tracks []string) error {
	defer e.cache.forgetPlaylists()

	return e.next.AddToPlaylist(ctx, playlist, tracks) //nolint:wrapcheck // The editor says what failed.
}

// CreatePlaylist creates a playlist, as [source.PlaylistEditor.CreatePlaylist] does.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - tracks: the tracks' Refs.
//
// Returns:
//   - catalog.Playlist: the playlist.
//   - error: the editor's failure.
func (e *editor) CreatePlaylist(ctx context.Context, name string, tracks []string) (catalog.Playlist, error) {
	defer e.cache.forgetPlaylists()

	return e.next.CreatePlaylist(ctx, name, tracks) //nolint:wrapcheck // The editor says what failed.
}

// DeletePlaylist deletes a playlist, as [source.PlaylistEditor.DeletePlaylist] does.
//
// Parameters:
//   - ctx: bounds the change.
//   - playlist: the playlist's Ref.
//
// Returns:
//   - error: the editor's failure.
func (e *editor) DeletePlaylist(ctx context.Context, playlist string) error {
	defer e.cache.forgetPlaylists()

	return e.next.DeletePlaylist(ctx, playlist) //nolint:wrapcheck // The editor says what failed.
}

// MoveInPlaylist moves an entry, as [source.PlaylistEditor.MoveInPlaylist] does.
//
// Parameters:
//   - ctx: bounds the change.
//   - playlist: the playlist's Ref.
//   - entry: the entry to move.
//   - after: the entry it is to follow, or nil.
//
// Returns:
//   - error: the editor's failure.
func (e *editor) MoveInPlaylist(
	ctx context.Context, playlist string, entry catalog.PlaylistEntry, after *catalog.PlaylistEntry,
) error {
	defer e.cache.forgetPlaylists()

	return e.next.MoveInPlaylist(ctx, playlist, entry, after) //nolint:wrapcheck // The editor says what failed.
}

// RemoveFromPlaylist removes entries, as [source.PlaylistEditor.RemoveFromPlaylist] does.
//
// Parameters:
//   - ctx: bounds the change.
//   - playlist: the playlist's Ref.
//   - entries: the entries to remove.
//
// Returns:
//   - error: the editor's failure.
func (e *editor) RemoveFromPlaylist(ctx context.Context, playlist string, entries []catalog.PlaylistEntry) error {
	defer e.cache.forgetPlaylists()

	return e.next.RemoveFromPlaylist(ctx, playlist, entries) //nolint:wrapcheck // The editor says what failed.
}

// RenamePlaylist renames a playlist, as [source.PlaylistEditor.RenamePlaylist] does.
//
// Parameters:
//   - ctx: bounds the change.
//   - playlist: the playlist's Ref.
//   - name: the new name.
//
// Returns:
//   - error: the editor's failure.
func (e *editor) RenamePlaylist(ctx context.Context, playlist, name string) error {
	defer e.cache.forgetPlaylists()

	return e.next.RenamePlaylist(ctx, playlist, name) //nolint:wrapcheck // The editor says what failed.
}

// forgetPlaylists drops the kept playlist listings and playlist tracks. A call that is waiting on
// the browser behind the cache as it runs keeps nothing once it answers, as after a refresh.
func (b *browser) forgetPlaylists() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.generation++

	for req, held := range b.entries {
		if req.kind == kindPlaylists || req.kind == kindPlaylistTracks {
			b.order.Remove(held.el)

			b.held -= held.answer.rows()
			delete(b.entries, req)
		}
	}
}
