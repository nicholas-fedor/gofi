// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package app wires the application together and runs it.
package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
)

// Run executes the gofi command line and returns the process exit code.
//
// Returns:
//   - 0 on success, 1 when the command fails.
func Run() int {
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt, syscall.SIGTERM,
	)
	defer cancel()

	err := cmd.NewRootCmd().ExecuteContext(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "gofi: %v\n", err)

		return 1
	}

	return 0
}
