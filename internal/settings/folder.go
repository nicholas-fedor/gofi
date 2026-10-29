// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"errors"
	"fmt"
	"os"
)

// ErrNotFolder is returned for a path that names something other than a folder.
var ErrNotFolder = errors.New("not a folder")

// ExpandFolder resolves a path as [ExpandPath] does, as the music folders setting stores it. It
// checks that the path names a folder that is there.
//
// Parameters:
//   - path: the path the user gave, such as ~/Music.
//
// Returns:
//   - string: the absolute path.
//   - error: what [ExpandPath] returns, a missing path as [os.ErrNotExist] reports it,
//     [ErrNotFolder] for a path that names a file, or the failure to look the path up.
func ExpandFolder(path string) (string, error) {
	root, err := ExpandPath(path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(root)

	switch {
	case err != nil:
		return root, fmt.Errorf("look up the folder: %w", err)
	case !info.IsDir():
		return root, fmt.Errorf("%w: %s", ErrNotFolder, root)
	default:
		return root, nil
	}
}
