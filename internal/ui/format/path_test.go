// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
)

// TestHomePath covers folders in the home directory gaining a tilde, and other folders, and
// folders that only start with the home directory's name, staying as they are.
func TestHomePath(t *testing.T) {
	t.Parallel()

	// tests lists each path with how the TUI shows it.
	tests := []struct {
		// path is the folder.
		path string
		// want is how the TUI shows it.
		want string
	}{
		{path: xdg.Home, want: "~"},
		{path: filepath.Join(xdg.Home, "Music", "Jazz"), want: "~/Music/Jazz"},
		{path: xdg.Home + "-music", want: xdg.Home + "-music"},
		{path: "/mnt/nas/music", want: "/mnt/nas/music"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, HomePath(tt.path))
		})
	}
}
