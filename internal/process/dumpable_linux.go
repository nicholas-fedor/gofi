// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package process

import "golang.org/x/sys/unix"

// undumpable clears the PR_SET_DUMPABLE flag of the process.
//
// Processes of the same user then cannot trace it or read its memory, and it writes no core dump.
// It can still read its own files under /proc. A failure leaves the process as the OS started it,
// which is all gofi can do.
func undumpable() {
	_ = unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) //nolint:errcheck // See the doc comment.
}
