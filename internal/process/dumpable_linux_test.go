// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package process

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// TestUndumpable covers the process refusing to be traced once undumpable runs, while its own
// files under /proc stay readable to it.
func TestUndumpable(t *testing.T) {
	t.Parallel()

	undumpable()

	dumpable, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	require.NoError(t, err)
	assert.Zero(t, dumpable)

	_, err = os.Readlink("/proc/self/exe")
	require.NoError(t, err, "the process still reads its own files")
}
