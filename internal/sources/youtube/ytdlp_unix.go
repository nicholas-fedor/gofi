// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package youtube

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// group runs yt-dlp in a process group of its own and kills the whole group when its context
// ends, so the JavaScript runtime yt-dlp starts to solve YouTube's challenges dies with it.
//
// Parameters:
//   - cmd: the process, not started.
func group(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}

		if err != nil {
			return fmt.Errorf("kill yt-dlp: %w", err)
		}

		return nil
	}
}
