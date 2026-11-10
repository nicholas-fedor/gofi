// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package attach

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// watchResizes reports the terminal's size each time the terminal says it changed, until ctx is
// canceled.
//
// Parameters:
//   - ctx: cancellation for the watch.
//   - out: the terminal.
//
// Returns:
//   - <-chan tty.Size: the latest size, one slot.
func watchResizes(ctx context.Context, out *os.File) <-chan tty.Size {
	signals := make(chan os.Signal, 1)
	resized := make(chan tty.Size, 1)

	signal.Notify(signals, syscall.SIGWINCH)

	go func() {
		defer signal.Stop(signals)

		for {
			select {
			case <-ctx.Done():
				return
			case <-signals:
				width, height, err := term.GetSize(int(out.Fd()))
				if err != nil {
					continue
				}

				select {
				case <-resized:
				default:
				}

				resized <- tty.Size{Width: width, Height: height}
			}
		}
	}()

	return resized
}
