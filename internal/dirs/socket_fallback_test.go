// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux || darwin

package dirs

import (
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTempDir covers the socket's fallback directory being named for the user, inside the
// temporary directory that TMPDIR names. It sets the environment, so it does not run in
// parallel.
func TestTempDir(t *testing.T) {
	t.Setenv("TMPDIR", "/var/tmp/short")

	assert.Equal(t, "/var/tmp/short/gofi-"+strconv.Itoa(os.Getuid()), tempDir())
}
