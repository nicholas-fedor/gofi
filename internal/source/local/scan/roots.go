// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"os"

	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// ErrNoFolders is returned by [Roots] when no music folder is set and the OS music folder is not
// there. It is the caller's mistake.
var ErrNoFolders = refusal.New("no music folders, set local.paths with gofi config set")

// Roots returns the folders a scan of the library indexes: the music folders the settings hold,
// or the OS music folder when they hold none and it is there.
//
// Parameters:
//   - folders: the local.paths setting.
//   - music: the OS music folder, or "" when the OS names none.
//
// Returns:
//   - []string: the folders.
//   - error: [ErrNoFolders].
func Roots(folders []string, music string) ([]string, error) {
	if len(folders) > 0 {
		return folders, nil
	}

	if music == "" {
		return nil, ErrNoFolders
	}

	_, err := os.Stat(music)
	if err != nil {
		return nil, ErrNoFolders
	}

	return []string{music}, nil
}
