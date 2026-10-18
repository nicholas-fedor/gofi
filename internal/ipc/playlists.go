// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// PlaylistKeeper keeps the instance's own playlists. Nothing it takes or returns holds an
// address or a credential.
type PlaylistKeeper interface {
	// Create creates an empty playlist.
	Create(ctx context.Context, name string) (playlists.Playlist, error)
	// Rename renames a playlist.
	Rename(ctx context.Context, name, newName string) (playlists.Playlist, error)
	// Delete deletes a playlist with its entries.
	Delete(ctx context.Context, name string) (playlists.Playlist, error)
	// Add adds items to the end of a playlist.
	Add(ctx context.Context, name string, items []playback.Item) (playlists.Added, error)
	// Remove removes the entries at positions, from 0.
	Remove(ctx context.Context, name string, positions []int) (playlists.Playlist, error)
	// Move moves an entry from one position to another, from 0.
	Move(ctx context.Context, name string, from, to int) (playlists.Playlist, error)
	// Find returns the playlist a name names.
	Find(ctx context.Context, name string) (playlists.Playlist, error)
	// Items returns the items that play a playlist, leaving out and counting the entries that
	// cannot play.
	Items(ctx context.Context, id int64) ([]playback.Item, int, error)
}

// playlistNameParams names a playlist.
type playlistNameParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
}

// playlistRenameParams renames a playlist.
type playlistRenameParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// NewName is its new name.
	NewName string `json:"newName"`
}

// playlistAddParams adds queue items to a playlist.
type playlistAddParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Pick is current, for the current item, or queue, for every queued item.
	Pick string `json:"pick"`
}

// playlistRemoveParams removes entries from a playlist.
type playlistRemoveParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Positions are the entries' positions, from 0.
	Positions []int `json:"positions"`
}

// playlistMoveParams moves an entry of a playlist.
type playlistMoveParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// From is the entry's position, from 0.
	From int `json:"from"`
	// To is its new position, from 0.
	To int `json:"to"`
}

// playlistPlayParams plays a playlist.
type playlistPlayParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Shuffle turns shuffle on and starts at a random entry.
	Shuffle bool `json:"shuffle"`
}

// playlistResult describes a playlist a call changed.
type playlistResult struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Count is how many entries it holds.
	Count int `json:"count"`
	// DurationMs is the total length of its entries, in milliseconds.
	DurationMs int64 `json:"durationMs"`
}

// playlistAddedResult is what an add to a playlist did.
type playlistAddedResult struct {
	// Playlist is the playlist after the add.
	Playlist playlistResult `json:"playlist"`
	// Added is how many items were added.
	Added int `json:"added"`
	// Skipped is how many were left out, such as radio stations.
	Skipped int `json:"skipped"`
}

// playlistPlayedResult is what playing a playlist queued.
type playlistPlayedResult struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Played is how many entries were queued.
	Played int `json:"played"`
	// Skipped is how many entries were left out, as they cannot play.
	Skipped int `json:"skipped"`
}

// Playlist method names.
const (
	// methodPlaylistCreate creates a playlist.
	methodPlaylistCreate = "playlist.create"
	// methodPlaylistRename renames a playlist.
	methodPlaylistRename = "playlist.rename"
	// methodPlaylistDelete deletes a playlist.
	methodPlaylistDelete = "playlist.delete"
	// methodPlaylistAdd adds the current item or the queue to a playlist.
	methodPlaylistAdd = "playlist.add"
	// methodPlaylistRemove removes entries from a playlist.
	methodPlaylistRemove = "playlist.remove"
	// methodPlaylistMove moves an entry of a playlist.
	methodPlaylistMove = "playlist.move"
	// methodPlaylistPlay replaces the queue with a playlist and plays it.
	methodPlaylistPlay = "playlist.play"
)

// playlistRefusals are the playlist failures that are the client's mistake.
var playlistRefusals = []error{
	playlists.ErrBadName, playlists.ErrExists, playlists.ErrNoPlaylist, playlists.ErrNoEntry,
	playlists.ErrNothingToAdd, playlists.ErrNotKept, playlists.ErrFull, playlists.ErrNothingToPlay,
	playlists.ErrNothingPlaying, playlists.ErrQueueEmpty, playlists.ErrBadPick,
}

// The library keeps the instance's playlists, and so does the keeper that tells of each change.
var (
	_ PlaylistKeeper = (*playlists.Library)(nil)
	_ PlaylistKeeper = playlists.Keeper{}
)

// UsePlaylists adds the playlist methods, whose changes keeper makes. Call it before Serve.
//
// Parameters:
//   - keeper: the instance's playlists.
func (s *Server) UsePlaylists(keeper PlaylistKeeper) {
	maps.Copy(s.methods, s.playlistHandlers(keeper))
}

// playlistHandlers returns the handlers of the playlist methods.
//
// Parameters:
//   - keeper: the instance's playlists.
//
// Returns:
//   - map[string]handler: the handlers by method name.
func (s *Server) playlistHandlers(keeper PlaylistKeeper) map[string]handler {
	type (
		named   = playlistNameParams
		changed = playlistResult
	)

	return map[string]handler{
		methodPlaylistCreate: withResult(func(ctx context.Context, params named) (changed, error) {
			return changedPlaylist("create playlist")(keeper.Create(ctx, params.Name))
		}),
		methodPlaylistRename: withResult(func(ctx context.Context, params playlistRenameParams) (changed, error) {
			return changedPlaylist("rename playlist")(keeper.Rename(ctx, params.Name, params.NewName))
		}),
		methodPlaylistDelete: withResult(func(ctx context.Context, params named) (changed, error) {
			return changedPlaylist("delete playlist")(keeper.Delete(ctx, params.Name))
		}),
		methodPlaylistAdd: withResult(func(ctx context.Context, params playlistAddParams) (playlistAddedResult, error) {
			return s.addToPlaylist(ctx, keeper, params)
		}),
		methodPlaylistRemove: withResult(func(ctx context.Context, params playlistRemoveParams) (changed, error) {
			return changedPlaylist("remove from playlist")(keeper.Remove(ctx, params.Name, params.Positions))
		}),
		methodPlaylistMove: withResult(func(ctx context.Context, params playlistMoveParams) (changed, error) {
			return changedPlaylist("move in playlist")(keeper.Move(ctx, params.Name, params.From, params.To))
		}),
		methodPlaylistPlay: withResult(
			func(ctx context.Context, params playlistPlayParams) (playlistPlayedResult, error) {
				return s.playPlaylist(ctx, keeper, params)
			},
		),
	}
}

// addToPlaylist adds the current item, or every queued item, to the end of a playlist.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - keeper: the instance's playlists.
//   - params: the playlist and which items to take.
//
// Returns:
//   - playlistAddedResult: the playlist after the add, and how many items were added and left
//     out.
//   - error: a refusal for nothing playing, an empty queue or a name nothing has, or the
//     controller or write failure.
func (s *Server) addToPlaylist(
	ctx context.Context, keeper PlaylistKeeper, params playlistAddParams,
) (playlistAddedResult, error) {
	pick, err := playlists.ParsePick(params.Pick)
	if err != nil {
		return playlistAddedResult{}, playlistError("add to playlist", err)
	}

	st, err := s.ctrl.State(ctx)
	if err != nil {
		return playlistAddedResult{}, fmt.Errorf("read state: %w", err)
	}

	saved := st.Saved()

	items, err := playlists.Take(&saved, pick)
	if err != nil {
		return playlistAddedResult{}, playlistError("add to playlist", err)
	}

	added, err := keeper.Add(ctx, params.Name, items)
	if err != nil {
		return playlistAddedResult{}, playlistError("add to playlist", err)
	}

	return playlistAddedResult{
		Playlist: playlistResultOf(&added.Playlist), Added: added.Added, Skipped: added.Skipped,
	}, nil
}

// playPlaylist replaces the queue with the entries of a playlist that can play, and plays them,
// once the first opens, as playItems waits for. A shuffled play turns shuffle on and starts at
// a random entry. Otherwise the play starts at the first entry, in the shuffle mode the player
// is in.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - keeper: the instance's playlists.
//   - params: the playlist, and whether to shuffle it.
//
// Returns:
//   - playlistPlayedResult: how many entries were queued and left out.
//   - error: a refusal for a name nothing has or a playlist with nothing that can play, or the
//     lookup or controller failure, or why nothing opened.
func (s *Server) playPlaylist(
	ctx context.Context, keeper PlaylistKeeper, params playlistPlayParams,
) (playlistPlayedResult, error) {
	playlist, err := keeper.Find(ctx, params.Name)
	if err != nil {
		return playlistPlayedResult{}, playlistError("find playlist", err)
	}

	items, skipped, err := keeper.Items(ctx, playlist.ID)
	if err != nil {
		return playlistPlayedResult{}, playlistError("list playlist", err)
	}

	if len(items) == 0 {
		return playlistPlayedResult{}, playlistError("play playlist", playlists.ErrNothingToPlay)
	}

	start := 0

	if params.Shuffle {
		err = s.ctrl.SetShuffle(ctx, true)
		if err != nil {
			return playlistPlayedResult{}, failed("set shuffle", err)
		}

		start = rand.IntN(len(items)) //nolint:gosec // The first entry of a shuffle needs no secrecy.
	}

	err = s.playItems(ctx, items, start)
	if err != nil {
		return playlistPlayedResult{}, err
	}

	return playlistPlayedResult{Name: playlist.Name, Played: len(items), Skipped: skipped}, nil
}

// changedPlaylist turns the result of a change to a playlist into its wire form.
//
// Parameters:
//   - action: what the call was doing.
//
// Returns:
//   - func(playlists.Playlist, error) (playlistResult, error): takes the change's results and
//     returns the wire form, or the failure in its wire form.
func changedPlaylist(action string) func(playlists.Playlist, error) (playlistResult, error) {
	return func(playlist playlists.Playlist, err error) (playlistResult, error) {
		if err != nil {
			return playlistResult{}, playlistError(action, err)
		}

		return playlistResultOf(&playlist), nil
	}
}

// playlistError turns a playlist failure into its wire form: a name nothing has or one taken, a
// position outside the playlist, or nothing to add or play is the client's mistake, and anything
// else failed in the instance.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure.
//
// Returns:
//   - error: a [CodeInvalidParams] error with the failure's own message, or the wrapped failure.
func playlistError(action string, err error) error {
	for _, refusal := range playlistRefusals {
		if errors.Is(err, refusal) {
			return &Error{Message: err.Error(), Code: CodeInvalidParams}
		}
	}

	return fmt.Errorf("%s: %w", action, err)
}

// playlistResultOf turns a playlist into its wire form.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - playlistResult: the wire form.
func playlistResultOf(playlist *playlists.Playlist) playlistResult {
	return playlistResult{
		Name: playlist.Name, Count: playlist.Count, DurationMs: playlist.Duration.Milliseconds(),
	}
}
