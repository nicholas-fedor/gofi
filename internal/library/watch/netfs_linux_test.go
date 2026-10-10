// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package watch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOnNetwork covers statfs on a test's temporary folder, which is local, and on a folder
// that is not there, which fails.
func TestOnNetwork(t *testing.T) {
	t.Parallel()

	remote, err := onNetwork(t.TempDir())
	require.NoError(t, err)
	assert.False(t, remote)

	_, err = onNetwork(filepath.Join(t.TempDir(), "gone"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
