// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/confirm"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// errNeedsYes is returned for a delete with no terminal to ask on and no --yes.
var errNeedsYes = errors.New("deleting a playlist asks first: pass --yes when no terminal can answer")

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
//   - error: a playlists error such as [playlists.ErrChanged], the refusal of ask with no
//     terminal, or the read, connect or write failure.
func deletePlaylist(ctx context.Context, out io.Writer, dataDir, name string, ask confirm.Func) error {
	playlist, err := find(ctx, dataDir, name)
	if err != nil {
		return err
	}

	yes, err := ask(fmt.Sprintf("Delete %s and its %s? [y/N] ", playlist.Name, format.Tracks(playlist.Count)))
	if err != nil {
		return err
	}

	if !yes {
		return output.Line(out, "Kept %s.\n", playlist.Name)
	}

	return withPlaylists(ctx, dataDir, func(ctx context.Context, svc playlists.Service) error {
		// The playlist the question named, with the count it showed, rather than another lookup
		// of name. One that changed since is refused.
		deleted, deleteErr := svc.Delete(ctx, playlist.ID, playlist.Count)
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
	var playlist playlists.Playlist

	err := session.LookUp(ctx, dataDir, func(ctx context.Context, sess *session.Session) error {
		found, findErr := playlists.NewLibrary(sess.Store, resume.LoadFrom(sess.Store)).Find(ctx, name)

		playlist = found

		return findErr //nolint:wrapcheck // The playlists errors say what failed.
	})
	if err != nil {
		return playlists.Playlist{}, err //nolint:wrapcheck // The lookup's errors say what failed.
	}

	return playlist, nil
}
