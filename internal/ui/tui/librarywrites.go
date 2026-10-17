// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
)

// favoritesChangedMsg reports that the favorites changed, such as through gofi favorite add over
// the socket, so the views mark their rows again and an open Favorites detail lists them again.
type favoritesChangedMsg struct{}

// historyChangedMsg reports that the history changed: a play counted, or gofi history clear
// cleared it, so an open Recently played detail lists the plays again.
type historyChangedMsg struct{}

// favoriteWrites keeps the favorites for the IPC server, through the same library the TUI marks
// its rows from, and tells the TUI of every change a command makes. The reads pass through.
type favoriteWrites struct {
	// Library keeps the favorites and answers the reads.
	*favorites.Library

	// send hands favoritesChangedMsg to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
}

// historyWrites keeps the history for the IPC server and the follower of the plays, through the
// same log the TUI lists the plays from, and tells the TUI of every play it records and of a
// clear. The reads pass through.
type historyWrites struct {
	// Log keeps the plays and answers the reads.
	*history.Log

	// send hands historyChangedMsg to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
}

// The running gofi's commands change the favorites and the history through the TUI's libraries,
// and the follower of the plays records them through the same log.
var (
	_ ipc.FavoriteKeeper = favoriteWrites{Library: nil, send: nil}
	_ ipc.HistoryKeeper  = historyWrites{Log: nil, send: nil}
	_ history.Recorder   = historyWrites{Log: nil, send: nil}
)

// Add marks a favorite and tells the TUI.
//
// Parameters:
//   - ctx: bounds the write.
//   - fav: the favorite.
//
// Returns:
//   - bool: whether it was not a favorite before.
//   - error: the library's refusal or failure.
func (w favoriteWrites) Add(ctx context.Context, fav *favorites.Favorite) (bool, error) {
	added, err := w.Library.Add(ctx, fav)

	return added, w.told(err)
}

// Remove unmarks a favorite and tells the TUI.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: the favorite's kind, source and ref.
//
// Returns:
//   - bool: whether it was a favorite.
//   - error: the write failure.
func (w favoriteWrites) Remove(ctx context.Context, key favorites.Key) (bool, error) {
	removed, err := w.Library.Remove(ctx, key)

	return removed, w.told(err)
}

// told tells the TUI of a change to the favorites that went through.
//
// Parameters:
//   - err: the change's failure, or nil.
//
// Returns:
//   - error: err, as the library returned it.
func (w favoriteWrites) told(err error) error {
	if err == nil {
		w.send(favoritesChangedMsg{})
	}

	return err
}

// Clear deletes every play and tells the TUI.
//
// Parameters:
//   - ctx: bounds the write.
//
// Returns:
//   - int: how many plays there were.
//   - error: the write failure.
func (w historyWrites) Clear(ctx context.Context) (int, error) {
	cleared, err := w.Log.Clear(ctx)

	return cleared, w.told(err)
}

// Record keeps a play and tells the TUI.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - heard: the play.
//
// Returns:
//   - error: the lookup or write failure.
func (w historyWrites) Record(ctx context.Context, heard *history.Heard) error {
	return w.told(w.Log.Record(ctx, heard))
}

// told tells the TUI of a change to the history that went through.
//
// Parameters:
//   - err: the change's failure, or nil.
//
// Returns:
//   - error: err, as the log returned it.
func (w historyWrites) told(err error) error {
	if err == nil {
		w.send(historyChangedMsg{})
	}

	return err
}
