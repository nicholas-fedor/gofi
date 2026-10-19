// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
)

// Run executes the gofi command line and returns the process exit code. The root command builds
// the player through play only when it runs without a subcommand, and gofi serve builds it
// through serve.
//
// Returns:
//   - 0 on success, 1 when the command fails.
func Run() int {
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt, syscall.SIGTERM,
	)
	defer cancel()

	err := cmd.NewRootCmd(servers(), play, serve).ExecuteContext(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "gofi: %v\n", err)

		return 1
	}

	return 0
}
