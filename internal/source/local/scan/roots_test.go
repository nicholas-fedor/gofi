// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRoots covers the folders a scan indexes: the music folders the settings hold, or else the
// OS music folder when it is there. It also covers none to scan when the OS names none or it is
// not there.
func TestRoots(t *testing.T) {
	t.Parallel()

	music := t.TempDir()
	gone := filepath.Join(t.TempDir(), "Music")

	// tests lists each setting and OS music folder with the folders a scan indexes.
	tests := []struct {
		// wantErr is the error, or nil.
		wantErr error
		// name names the case.
		name string
		// music is the OS music folder.
		music string
		// folders is the local.paths setting.
		folders []string
		// want is the folders scanned.
		want []string
	}{
		{name: "set", folders: []string{"/srv/music"}, music: music, want: []string{"/srv/music"}},
		{name: "os folder", folders: nil, music: music, want: []string{music}},
		{name: "os folder not there", folders: nil, music: gone, wantErr: ErrNoFolders},
		{name: "no os folder", folders: nil, music: "", wantErr: ErrNoFolders},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Roots(tt.folders, tt.music)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
