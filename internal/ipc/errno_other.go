// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package ipc

import (
	"errors"
	"syscall"
)

// hungUp reports whether err is how the system fails a send to a peer that hung up.
//
// A send to a closed peer fails with EPIPE, or with ECONNRESET when the peer closed with data
// still unread.
//
// Parameters:
//   - err: the send failure.
//
// Returns:
//   - bool: whether the peer hung up.
func hungUp(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)
}

// refused reports whether err is how the system fails a connect to a socket nobody listens on.
//
// Parameters:
//   - err: the connect failure.
//
// Returns:
//   - bool: whether the connect was refused.
func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED)
}
