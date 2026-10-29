// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/favorite"
)

// TestTargetOf covers what the flags of favorite add and remove name:
//   - the current track.
//   - its album or artist.
//   - a station.
//   - a station with --album, which is refused.
func TestTargetOf(t *testing.T) {
	t.Parallel()

	// tests lists flags and the target each names.
	tests := []struct {
		name  string
		flags favorite.TargetFlags
		want  favorites.Target
	}{
		{name: "track", flags: favorite.TargetFlags{Current: true}, want: favorites.Target{Kind: favorites.KindTrack}},
		{
			name:  "album",
			flags: favorite.TargetFlags{Current: true, Album: true},
			want:  favorites.Target{Kind: favorites.KindAlbum},
		},
		{
			name:  "artist",
			flags: favorite.TargetFlags{Current: true, Artist: true},
			want:  favorites.Target{Kind: favorites.KindArtist},
		},
		{
			name:  "station",
			flags: favorite.TargetFlags{Station: "Groove Salad"},
			want:  favorites.Target{Station: "Groove Salad", Kind: favorites.KindStation},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := targetOf(&tt.flags)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	_, err := targetOf(&favorite.TargetFlags{Station: "Groove Salad", Album: true})
	require.ErrorIs(t, err, ErrBadTarget)
}
