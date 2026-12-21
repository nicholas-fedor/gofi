// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// errMixedArgs is returned when files and links are passed to gofi play together.
var errMixedArgs = errors.New("play takes files or links, not both")

// play replaces the queue with files, or with what links name, such as YouTube videos and
// playlists, which the running gofi reads, and plays them. With no arguments it resumes.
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

	linked := 0

	for _, arg := range args {
		if links.IsLink(arg) {
			linked++
		}
	}

	switch {
	case linked == len(args):
		return wrap("play", player.PlayLinks(ctx, args))
	case linked > 0:
		return errMixedArgs
	default:
		// Every argument is a file or a folder.
	}

	paths, err := absolutePaths(args)
	if err != nil {
		return err
	}

	return wrap("play", player.Play(ctx, paths))
}

// absolutePaths turns command arguments into absolute paths, with the home directory for a leading
// ~. The running gofi finds each path, and turns a folder into the audio files under it.
//
// Parameters:
//   - args: files and folders.
//
// Returns:
//   - []string: the absolute paths, in argument order.
//   - error: the failure to look up the home or working directory.
func absolutePaths(args []string) ([]string, error) {
	paths := make([]string, 0, len(args))

	for _, arg := range args {
		path, err := absolute(arg)
		if err != nil {
			return nil, err
		}

		paths = append(paths, path)
	}

	return paths, nil
}

// absolute resolves a leading ~ in a path and makes the path absolute.
//
// Parameters:
//   - arg: the path as typed.
//
// Returns:
//   - string: the absolute path.
//   - error: the failure to look up the home or working directory.
func absolute(arg string) (string, error) {
	if arg == "~" || strings.HasPrefix(arg, "~"+string(filepath.Separator)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home directory: %w", err)
		}

		arg = filepath.Join(home, arg[1:])
	}

	path, err := filepath.Abs(arg)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", arg, err)
	}

	return path, nil
}
