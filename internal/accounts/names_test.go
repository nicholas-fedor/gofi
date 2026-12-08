// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCheckName covers the names a source may take and the ones refused. It refuses names
// outside the allowed form. It refuses the names of the local music folders and of gofi's own
// playlists in any case. Names that only start with them are allowed.
func TestCheckName(t *testing.T) {
	t.Parallel()

	// tests lists each name and the error CheckName wraps, or nil.
	tests := []struct {
		// want is the error, or nil.
		want error
		// name is the source name.
		name string
	}{
		{name: "home", want: nil},
		{name: "attic.lan", want: nil},
		{name: "locale", want: nil},
		{name: "local2", want: nil},
		{name: "local", want: ErrReservedName},
		{name: "Local", want: ErrReservedName},
		{name: "LOCAL", want: ErrReservedName},
		{name: "gofi", want: ErrReservedName},
		{name: "Gofi", want: ErrReservedName},
		{name: "GOFI", want: ErrReservedName},
		{name: "gofi2", want: nil},
		{name: "my server", want: ErrBadName},
		{name: "", want: ErrBadName},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckName(tt.name)
			if tt.want == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestKey covers a source keyed by its kind and its ID, whatever software its server runs.
func TestKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "subsonic:3", (&Account{Kind: "subsonic", Server: "navidrome", ID: 3}).Key())
	assert.Equal(t, "subsonic:4", (&Account{Kind: "subsonic", ID: 4}).Key())
}

// TestDisplayName covers a source named after its kind in any case showing as the kind's label,
// or as the kind capitalized for a kind without a declaration, and any other name showing as it
// is.
func TestDisplayName(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		kind, label, name, want string
	}{
		{kind: KindSoundCloud, label: "SoundCloud", name: "soundcloud", want: "SoundCloud"},
		{kind: KindYouTube, label: "YouTube", name: "YOUTUBE", want: "YouTube"},
		{kind: KindPlex, label: "Plex", name: "plex", want: "Plex"},
		{kind: "funkwhale", label: "", name: "funkwhale", want: "Funkwhale"},
		{kind: KindSoundCloud, label: "SoundCloud", name: "den", want: "den"},
		{kind: KindSubsonic, label: "Subsonic", name: "navidrome", want: "navidrome"},
	} {
		acct := Account{Kind: tt.kind, Name: tt.name}
		assert.Equal(t, tt.want, acct.DisplayName(tt.label), tt.name)
	}
}
