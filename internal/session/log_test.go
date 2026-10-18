// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLogStart covers the start's log lines: the data directory, and on systems with file
// modes, the database file that opening the session made readable by the owner only.
func TestLogStart(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gofi.db"), nil, 0o644))

	sess, err := Open(t.Context(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	var out strings.Builder

	log := zerolog.New(&out)
	sess.LogStart(&log)

	assert.Contains(t, out.String(), `"data":"`+sess.Dirs.Data+`"`)
	assert.Contains(t, out.String(), "starting")

	if runtime.GOOS != "windows" {
		assert.Contains(t, out.String(), "made the database files readable by the owner only")
	}
}
