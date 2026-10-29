// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/source/youtube"
)

// errMixedArgs is returned when gofi play is given files and links together.
var errMixedArgs = errors.New("play takes files or links, not both")

// play replaces the queue with files and plays them, or with what links name. The running gofi
// reads the links, such as YouTube videos and playlists. With no arguments it resumes.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - args: files and directories, links, or none.
//
// Returns:
//   - error: a refusal of files and links together, or the path or call failure.
func play(ctx context.Context, player Player, args []string) error {
	if len(args) == 0 {
		return wrap("resume", player.Resume(ctx))
	}

	links := 0

	for _, arg := range args {
		if youtube.IsLink(arg) {
			links++
		}
	}

	switch {
	case links == len(args):
		return wrap("play", player.PlayLinks(ctx, args))
	case links > 0:
		return errMixedArgs
	default:
		// Every argument is a file or a folder.
	}

	paths, err := expandPaths(args)
	if err != nil {
		return err
	}

	return wrap("play", player.Play(ctx, paths, 0))
}
