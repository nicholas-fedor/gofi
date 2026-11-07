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

// Paths the tests read, relative to this package directory.
const (
	// tokensPath is the design tokens file exported from Penpot.
	tokensPath = "../../../../../../../design/tokens.json"
	// builtinPath is the directory of committed built-in theme files.
	builtinPath = "../../builtin"
)

// TestBuiltinThemesMatchTokens fails when the committed themes differ from what the design
// tokens generate. Run task generate after re-exporting tokens from Penpot.
func TestBuiltinThemesMatchTokens(t *testing.T) {
	t.Parallel()

	out := t.TempDir()
	require.NoError(t, run([]string{"gen", tokensPath, out}))

	want, err := filepath.Glob(filepath.Join(out, "*.toml"))
	require.NoError(t, err)

	got, err := filepath.Glob(filepath.Join(builtinPath, "*.toml"))
	require.NoError(t, err)
	require.Len(t, got, len(want), "theme count")

	for _, path := range want {
		fresh, readErr := os.ReadFile(path)
		require.NoError(t, readErr)

		committed, readErr := os.ReadFile(filepath.Join(builtinPath, filepath.Base(path)))
		require.NoError(t, readErr, "missing %s, run task generate", filepath.Base(path))
		assert.Equal(t, string(fresh), string(committed),
			"%s is stale, run task generate", filepath.Base(path))
	}
}

// TestRunErrors covers the generator rejecting too few arguments with its usage line, a tokens
// file that does not exist, and a theme with no color tokens.
func TestRunErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	require.ErrorIs(t, run([]string{"gen"}), errUsage)
	require.Error(t, run([]string{"gen", filepath.Join(dir, "missing.json"), dir}))

	bad := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(bad, []byte(`{"themes": {"x": {"color": {}}}}`), 0o600))
	require.Error(t, run([]string{"gen", bad, filepath.Join(dir, "out")}),
		"a theme without tokens is rejected")
}
