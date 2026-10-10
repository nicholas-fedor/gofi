// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows

package youtube

import "os/exec"

// group leaves the process as [exec.CommandContext] builds it, which kills yt-dlp when its
// context ends. Windows has no process groups to kill together.
//
// Parameters:
//   - _: the process, not started.
func group(_ *exec.Cmd) {}
