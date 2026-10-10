// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGenerate covers the pages a tree produces: the index and one page per available command,
// and none for hidden or deprecated commands. It also covers a stale command page being removed
// while other files in the directory stay.
func TestGenerate(t *testing.T) {
	t.Parallel()

	out := filepath.Join(t.TempDir(), "cli")
	require.NoError(t, os.MkdirAll(out, dirMode))

	for _, name := range []string{"app_gone.md", "notes.md"} {
		require.NoError(t, os.WriteFile(filepath.Join(out, name), []byte("old"), pageMode))
	}

	require.NoError(t, generate(newTestTree(), out))

	for _, name := range []string{indexFile, "app_group.md", "app_group_leaf.md", "notes.md"} {
		assert.FileExists(t, filepath.Join(out, name))
	}

	for _, name := range []string{"app_hidden.md", "app_old.md", "app_gone.md"} {
		assert.NoFileExists(t, filepath.Join(out, name))
	}
}

// TestGenerateFailures covers the setups generation reports instead of finishing: an output
// directory that cannot be created, and a page path taken by a directory.
func TestGenerateFailures(t *testing.T) {
	t.Parallel()

	// tests lists output setups and a fragment of each error.
	tests := []struct {
		setup func(t *testing.T, dir string) string
		name  string
		want  string
	}{
		{
			name: "output under a file",
			setup: func(t *testing.T, dir string) string {
				t.Helper()

				blocker := filepath.Join(dir, "blocker")
				require.NoError(t, os.WriteFile(blocker, []byte("not a directory"), pageMode))

				return filepath.Join(blocker, "cli")
			},
			want: "create",
		},
		{
			name: "index path is a directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()

				require.NoError(t, os.MkdirAll(filepath.Join(dir, indexFile), dirMode))

				return dir
			},
			want: indexFile,
		},
		{
			name: "command page path is a directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()

				require.NoError(t, os.MkdirAll(filepath.Join(dir, "app_group.md"), dirMode))

				return dir
			},
			want: "app_group.md",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := generate(newTestTree(), tt.setup(t, t.TempDir()))
			require.ErrorContains(t, err, tt.want)
		})
	}
}

// TestPruneBadPattern covers a root name that is not a valid file pattern, which is reported
// rather than matching nothing.
func TestPruneBadPattern(t *testing.T) {
	t.Parallel()

	err := prune(t.TempDir(), "[", nil)
	require.ErrorIs(t, err, filepath.ErrBadPattern)
}
