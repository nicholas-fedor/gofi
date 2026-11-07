// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package attach

import (
	"context"
	"os"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// watchResizes reports nothing, since this system tells of no resizes by signal.
//
// Returns:
//   - <-chan tty.Size: nil.
func watchResizes(context.Context, *os.File) <-chan tty.Size {
	return nil
}
