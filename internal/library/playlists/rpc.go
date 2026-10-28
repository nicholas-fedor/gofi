// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Shuffler turns the running gofi's shuffle on or off, as the playback controller does.
type Shuffler interface {
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// Player plays items in the running gofi, as the playback methods of playback/remote play them.
type Player interface {
	// Play replaces the queue with items, plays the one at start, and waits until the entry opens
	// or nothing does, returning the state the open ended in.
	Play(ctx context.Context, items []playback.Item, start int) (playback.State, error)
}

// nameParams names a playlist.
type nameParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
}

// renameParams renames a playlist.
type renameParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// NewName is its new name.
	NewName string `json:"newName"`
}

// addParams adds queue items to a playlist.
type addParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Pick is current, for the current item, or queue, for every queued item.
	Pick string `json:"pick"`
}

// removeParams removes entries from a playlist.
type removeParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Positions are the entries' positions, from 0.
	Positions []int `json:"positions"`
}

// moveParams moves an entry of a playlist.
type moveParams struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// From is the entry's position, from 0.
	From int `json:"from"`
	// To is its new position, from 0.
	To int `json:"to"`
}

// playParams plays a playlist.
type playParams struct {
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

// addedResult is what an add to a playlist did.
type addedResult struct {
	// Playlist is the playlist after the add.
	Playlist playlistResult `json:"playlist"`
	// Added is how many items were added.
	Added int `json:"added"`
	// Skipped is how many were left out, such as radio stations.
	Skipped int `json:"skipped"`
}

// playedResult is what playing a playlist queued.
type playedResult struct {
	// Name is the playlist's name.
	Name string `json:"name"`
	// Played is how many entries were queued.
	Played int `json:"played"`
	// Skipped is how many entries were left out, as they cannot play.
	Skipped int `json:"skipped"`
}

// The playlist methods.
var (
	// createMethod creates a playlist.
	createMethod = ipc.Method[nameParams, playlistResult]{Name: "playlist.create"}
	// renameMethod renames a playlist.
	renameMethod = ipc.Method[renameParams, playlistResult]{Name: "playlist.rename"}
	// deleteMethod deletes a playlist.
	deleteMethod = ipc.Method[nameParams, playlistResult]{Name: "playlist.delete"}
	// addMethod adds the current item or the queue to a playlist.
	addMethod = ipc.Method[addParams, addedResult]{Name: "playlist.add"}
	// removeMethod removes entries from a playlist.
	removeMethod = ipc.Method[removeParams, playlistResult]{Name: "playlist.remove"}
	// moveMethod moves an entry of a playlist.
	moveMethod = ipc.Method[moveParams, playlistResult]{Name: "playlist.move"}
	// playMethod replaces the queue with a playlist and plays it.
	playMethod = ipc.Method[playParams, playedResult]{Name: "playlist.play"}
)

// Serve registers the playlist methods of the running gofi, which change the playlists of lib and
// play them through player.
//
// Parameters:
//   - reg: the server.
//   - lib: the running gofi's playlists, which read its queue for an add.
//   - shuffler: turns shuffle on for a shuffled play.
//   - player: plays a playlist's entries and waits until the first opens.
func Serve(reg ipc.Registrar, lib *Library, shuffler Shuffler, player Player) {
	ipc.Register(reg, createMethod, func(ctx context.Context, params nameParams) (playlistResult, error) {
		return changed("create playlist")(lib.Create(ctx, params.Name))
	})
	ipc.Register(reg, renameMethod, func(ctx context.Context, params renameParams) (playlistResult, error) {
		return changed("rename playlist")(lib.Rename(ctx, params.Name, params.NewName))
	})
	ipc.Register(reg, deleteMethod, func(ctx context.Context, params nameParams) (playlistResult, error) {
		return changed("delete playlist")(lib.Delete(ctx, params.Name))
	})
	ipc.Register(reg, addMethod, func(ctx context.Context, params addParams) (addedResult, error) {
		return addPicked(ctx, lib, params)
	})
	ipc.Register(reg, removeMethod, func(ctx context.Context, params removeParams) (playlistResult, error) {
		return changed("remove from playlist")(lib.Remove(ctx, params.Name, params.Positions))
	})
	ipc.Register(reg, moveMethod, func(ctx context.Context, params moveParams) (playlistResult, error) {
		return changed("move in playlist")(lib.Move(ctx, params.Name, params.From, params.To))
	})
	ipc.Register(reg, playMethod, func(ctx context.Context, params playParams) (playedResult, error) {
		return play(ctx, lib, shuffler, player, params)
	})
}

// addPicked adds the running gofi's current item, or every item it queued, to the end of a
// playlist.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - lib: the running gofi's playlists.
//   - params: the playlist and which items to take.
//
// Returns:
//   - addedResult: the playlist after the add, and how many items were added and left out.
//   - error: a refusal for a bad pick, nothing playing, an empty queue or a name nothing has, or
//     the read or write failure.
func addPicked(ctx context.Context, lib *Library, params addParams) (addedResult, error) {
	pick, err := playback.ParsePick(params.Pick)
	if err != nil {
		return addedResult{}, failure("add to playlist", err)
	}

	added, err := lib.AddPicked(ctx, params.Name, pick)
	if err != nil {
		return addedResult{}, failure("add to playlist", err)
	}

	return addedResult{Playlist: resultOf(&added.Playlist), Added: added.Added, Skipped: added.Skipped}, nil
}

// play replaces the queue with the entries of a playlist that can play, and plays them once the
// first opens. A shuffled play turns shuffle on and starts at a random entry. Otherwise the play
// starts at the first entry, in the shuffle mode the player is in.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - lib: the running gofi's playlists.
//   - shuffler: turns shuffle on.
//   - player: plays the entries.
//   - params: the playlist, and whether to shuffle it.
//
// Returns:
//   - playedResult: how many entries were queued and left out.
//   - error: a refusal for a name nothing has or a playlist with nothing that can play, the
//     lookup or controller failure, or why nothing opened.
func play(
	ctx context.Context, lib *Library, shuffler Shuffler, player Player, params playParams,
) (playedResult, error) {
	playlist, err := lib.Find(ctx, params.Name)
	if err != nil {
		return playedResult{}, failure("find playlist", err)
	}

	items, skipped, err := lib.Items(ctx, playlist.ID)
	if err != nil {
		return playedResult{}, failure("list playlist", err)
	}

	if len(items) == 0 {
		return playedResult{}, ErrNothingToPlay
	}

	start := 0

	if params.Shuffle {
		err = shuffler.SetShuffle(ctx, true)
		if err != nil {
			return playedResult{}, fmt.Errorf("set shuffle: %w", err)
		}

		start = rand.IntN(len(items)) //nolint:gosec // The first entry of a shuffle needs no secrecy.
	}

	_, err = player.Play(ctx, items, start)
	if err != nil {
		return playedResult{}, err //nolint:wrapcheck // The player says what failed.
	}

	return playedResult{Name: playlist.Name, Played: len(items), Skipped: skipped}, nil
}

// changed turns the result of a change to a playlist into its wire form.
//
// Parameters:
//   - action: what the call was doing.
//
// Returns:
//   - func(Playlist, error) (playlistResult, error): takes the change's results and returns the
//     wire form, or the failure.
func changed(action string) func(Playlist, error) (playlistResult, error) {
	return func(playlist Playlist, err error) (playlistResult, error) {
		if err != nil {
			return playlistResult{}, failure(action, err)
		}

		return resultOf(&playlist), nil
	}
}

// failure returns a failure as the socket answers it: a refusal with its own message, as the
// caller's mistake, and any other failure under the call's action.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure.
//
// Returns:
//   - error: the refusal itself, or the wrapped failure.
func failure(action string, err error) error {
	if _, refused := errors.AsType[ipc.Refusal](err); refused {
		return err
	}

	return fmt.Errorf("%s: %w", action, err)
}

// resultOf turns a playlist into its wire form.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - playlistResult: the wire form.
func resultOf(playlist *Playlist) playlistResult {
	return playlistResult{
		Name: playlist.Name, Count: playlist.Count, DurationMs: playlist.Duration.Milliseconds(),
	}
}
