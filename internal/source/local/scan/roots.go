// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"fmt"
	"os"

	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// ErrNoFolders is returned by [Indexer.ScanLibrary] when there is no music folder: the settings
// hold none and the OS music folder is not there. It is the caller's mistake.
var ErrNoFolders = refusal.New("no music folders, set local.paths with gofi config set")

// MusicRoots returns the music folders: the ones the settings hold, or the OS music folder when
// they hold none and it is there. The scans of the library and the watch of the folders cover
// these.
//
// Parameters:
//   - ctx: bounds the settings read.
//
// Returns:
//   - []string: the folders, none when the settings hold none and the OS music folder is not
//     there.
//   - error: the settings failure.
func (ix *Indexer) MusicRoots(ctx context.Context) ([]string, error) {
	folders, err := settings.Get(ctx, ix.cfg, settings.LocalPaths)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settings.LocalPathsKey, err)
	}

	return rootsOrMusic(folders, ix.music), nil
}

// rootsOrMusic returns the music folders the settings hold, or the OS music folder when they
// hold none and it is there.
//
// Parameters:
//   - folders: the local.paths setting.
//   - music: the OS music folder, or "" when the OS names none.
//
// Returns:
//   - []string: the folders, or nil.
func rootsOrMusic(folders []string, music string) []string {
	if len(folders) > 0 {
		return folders
	}

	if music == "" {
		return nil
	}

	_, err := os.Stat(music)
	if err != nil {
		return nil
	}

	return []string{music}
}
