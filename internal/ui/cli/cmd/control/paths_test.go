// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAbsolutePaths covers making the paths absolute, in argument order: a path from the
// working directory, an absolute path kept as it is, and a leading ~ resolving to the home
// directory. Whether each path is there is the running gofi's to find.
func TestAbsolutePaths(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	wd, err := os.Getwd()
	require.NoError(t, err)

	got, err := absolutePaths([]string{"b", "/music/missing.flac", "~/x.flac", "~"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(wd, "b"), "/music/missing.flac", filepath.Join(home, "x.flac"), home,
	}, got)
}
