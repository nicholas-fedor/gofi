// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// errNoAudio is returned by [expandPaths] when the arguments name no playable files.
var errNoAudio = errors.New("no audio files")

// expandPaths turns command arguments into absolute file paths. A leading ~ is the home directory,
// and a directory stands for the audio files under it in name order.
//
// Parameters:
//   - args: files and directories.
//
// Returns:
//   - []string: the absolute file paths, in argument order.
//   - error: errNoAudio when nothing playable is named, or the lookup failure.
func expandPaths(args []string) ([]string, error) {
	var paths []string

	for _, arg := range args {
		path, err := absolute(arg)
		if err != nil {
			return nil, err
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("find %s: %w", arg, err)
		}

		if !info.IsDir() {
			paths = append(paths, path)

			continue
		}

		found, err := audioUnder(path)
		if err != nil {
			return nil, err
		}

		paths = append(paths, found...)
	}

	if len(paths) == 0 {
		return nil, errNoAudio
	}

	return paths, nil
}

// absolute resolves a leading ~ and makes arg absolute.
//
// Parameters:
//   - arg: the path as typed.
//
// Returns:
//   - string: the absolute path.
//   - error: the home or working directory lookup failure.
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

// audioUnder lists the files gofi can decode under dir, in name order.
//
// Parameters:
//   - dir: the directory to walk.
//
// Returns:
//   - []string: the file paths.
//   - error: the walk failure.
func audioUnder(dir string) ([]string, error) {
	var found []string

	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.Type().IsRegular() && codecs.ForName(path) != media.CodecUnknown {
			found = append(found, path)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}

	return found, nil
}
