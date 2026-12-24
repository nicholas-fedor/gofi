// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fixture

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// ErrNoFFmpeg is returned where ffmpeg is not installed, which decodes YouTube's and SoundCloud's
// audio.
var ErrNoFFmpeg = errors.New("ffmpeg is not installed")

// LinkFFmpeg links the installed ffmpeg into a folder, for a PATH that finds no other program.
//
// Parameters:
//   - dir: the folder, which exists.
//
// Returns:
//   - error: [ErrNoFFmpeg] where ffmpeg is not installed, or the failure to link it.
func LinkFFmpeg(dir string) error {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return ErrNoFFmpeg
	}

	err = os.Symlink(path, filepath.Join(dir, filepath.Base(path)))
	if err != nil {
		return fmt.Errorf("link ffmpeg: %w", err)
	}

	return nil
}

// NeedFFmpeg checks that ffmpeg is installed, for a test that plays audio only ffmpeg decodes.
//
// Returns:
//   - error: [ErrNoFFmpeg] where it is not.
func NeedFFmpeg() error {
	_, err := exec.LookPath("ffmpeg")
	if err != nil {
		return ErrNoFFmpeg
	}

	return nil
}
