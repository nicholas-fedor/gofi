// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// withPlaylists runs fn with the playlists of a data directory: the running gofi's while one
// runs, or a session's of the command's own otherwise, whose adds take from the saved queue gofi
// resumes.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withPlaylists(
	ctx context.Context, dataDir string, fn func(ctx context.Context, svc playlists.Service) error,
) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, playlists.Remote{Client: client}) },
		func(ctx context.Context, sess *session.Session) error {
			lib := playlists.NewLibrary(sess.Store)
			lib.UseQueue(func(ctx context.Context) (playback.Saved, error) {
				saved, err := resume.Load(ctx, sess.Store)
				if err != nil {
					return playback.Saved{}, fmt.Errorf("read the saved queue: %w", err)
				}

				return saved, nil
			})

			return fn(ctx, lib)
		},
	)
}

// tracks counts a playlist's entries in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 track or 12 tracks.
func tracks(n int) string {
	return format.Count(n, "track", "tracks")
}
