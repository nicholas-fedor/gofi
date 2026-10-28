// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"errors"
	"os/exec" //nolint:depguard // The harness looks ffmpeg up, never runs it, to skip what only it plays.
)

// ErrNoFFmpeg is returned where ffmpeg, which decodes YouTube's and SoundCloud's audio, is not
// installed.
var ErrNoFFmpeg = errors.New("ffmpeg is not installed")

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
