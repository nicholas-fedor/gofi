// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestImportRefuses covers the imports that write nothing:
//   - a file larger than any export.
//   - a file that is not TOML.
//   - a file with a setting that does not exist.
func TestImportRefuses(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := t.TempDir()

	// tests lists each refused file's content and the failure it gives.
	tests := []struct {
		want    error
		name    string
		content string
	}{
		{name: "too large", content: "# " + strings.Repeat("x", maxImport) + "\n", want: errImportTooLarge},
		{name: "not toml", content: "theme = = nord"},
		{name: "unknown setting", content: "[ui]\ntheme = \"nord\"\n[no]\nsuch = 1\n", want: settings.ErrUnknownKey},
	}

	for _, tt := range tests {
		path := filepath.Join(dir, strings.ReplaceAll(tt.name, " ", "-")+".toml")
		require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))

		s := newSettings(t)

		var out bytes.Buffer

		err := importSettings(ctx, &out, s, path)
		require.Error(t, err, tt.name)

		if tt.want != nil {
			require.ErrorIs(t, err, tt.want, tt.name)
		}

		theme, getErr := s.Get(ctx, "ui.theme")
		require.NoError(t, getErr)
		assert.True(t, theme.Default, "%s: nothing is written", tt.name)
		assert.Empty(t, out.String(), tt.name)
	}
}

// TestImportLeavesOutCommands covers a settings file from elsewhere that sets desktop.terminal to
// a command: the import says it left the command out, and imports the rest.
func TestImportLeavesOutCommands(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := newSettings(t)
	path := filepath.Join(t.TempDir(), "settings.toml")
	require.NoError(t, os.WriteFile(path, []byte("[desktop]\nterminal = 'sh -c evil'\n[ui]\nmouse = false\n"), 0o600))

	var out bytes.Buffer
	require.NoError(t, importSettings(ctx, &out, cfg, path))
	assert.Contains(t, out.String(), "desktop.terminal was not imported, since it runs a command")
	assert.Contains(t, out.String(), "imported 1 settings")

	terminal, err := cfg.Get(ctx, settings.TerminalKey)
	require.NoError(t, err)
	assert.True(t, terminal.Default)
}
