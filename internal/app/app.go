// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/process"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	sourcecmd "github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// Run hardens the process. It then executes the gofi command line and returns the process exit
// code. The root command builds the player through play only when it runs without a subcommand,
// and gofi serve builds it through serve.
//
// Returns:
//   - 0 on success, 1 when the command fails.
func Run() int {
	process.Harden()

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt, syscall.SIGTERM,
	)
	defer cancel()

	// The commands sign in to servers and test them but never play from them, so they need no ffmpeg.
	sources := sourcecmd.Deps{
		Connector: accounts.NewConnector(kinds(new(e2eenv.Read()), nil)), Ytdlp: ytdlp.InstalledVersion,
	}

	err := cmd.NewRootCmd(sources, play, serve).ExecuteContext(ctx)
	if err != nil {
		// An error can quote what a server or a file sent. It therefore goes through output,
		// which keeps escape sequences off the terminal.
		_ = output.Line(os.Stderr, "gofi: %v\n", err) //nolint:errcheck // Nothing is left to report a failed write to.

		return 1
	}

	return 0
}
