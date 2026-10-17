// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// ErrNeedsYes is returned for a delete with no terminal to ask on and no --yes.
var ErrNeedsYes = errors.New("deleting a playlist asks first: pass --yes when no terminal can answer")

// deletePlaylist deletes a playlist with its entries, once ask says yes. While gofi runs, the
// running gofi deletes it.
//
// Parameters:
//   - ctx: bounds the read, connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - ask: asks whether to delete it.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoPlaylist], [ErrNeedsYes] from ask, or
//     the read, connect or write failure.
func deletePlaylist(ctx context.Context, out io.Writer, dataDir, name string, ask confirm.Func) error {
	playlist, err := find(ctx, dataDir, name)
	if err != nil {
		return err
	}

	yes, err := ask(fmt.Sprintf("Delete %s and its %s? [y/N] ", playlist.Name, tracks(playlist.Count)))
	if err != nil {
		return err
	}

	if !yes {
		return output.Line(out, "Kept %s.\n", playlist.Name)
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		// The playlist the question named, as found then, rather than another lookup of name.
		deleted, deleteErr := keeper.DeletePlaylist(ctx, playlist.Name)
		if deleteErr != nil {
			return deleteErr //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return output.Line(out, "Deleted %s.\n", deleted.Name)
	})
}

// find reads the playlist a name names from the database, alongside a running gofi.
//
// Parameters:
//   - ctx: bounds opening and the query.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist.
//   - error: [playlists.ErrNoPlaylist], or the open or query failure.
func find(ctx context.Context, dataDir, name string) (playlists.Playlist, error) {
	sess, err := session.OpenReadOnly(ctx, dataDir)
	if err != nil {
		return playlists.Playlist{}, fmt.Errorf("open session: %w", err)
	}

	playlist, err := playlists.NewLibrary(sess.Store).Find(ctx, name)

	err = errors.Join(err, sess.Close())
	if err != nil {
		return playlists.Playlist{}, err
	}

	return playlist, nil
}
