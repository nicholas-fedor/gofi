// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRootsOrMusic covers the music folders: the ones the settings hold, or else the OS music
// folder when it is there. It also covers none when the OS names none or it is not there.
func TestRootsOrMusic(t *testing.T) {
	t.Parallel()

	music := t.TempDir()
	gone := filepath.Join(t.TempDir(), "Music")

	// tests lists each setting and OS music folder with the folders a scan indexes.
	tests := []struct {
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
		{name: "os folder not there", folders: nil, music: gone, want: nil},
		{name: "no os folder", folders: nil, music: "", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, rootsOrMusic(tt.folders, tt.music))
		})
	}
}
