// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/favorite"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
)

// TestDescribe covers how a favorite is named:
//   - by its title and artist.
//   - by its title alone without an artist.
//   - an artist by its name.
func TestDescribe(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Roads by Portishead", describe(&favorites.Favorite{
		Kind: favorites.KindTrack, Title: "Roads", Artist: "Portishead",
	}))
	assert.Equal(t, "Groove Salad", describe(&favorites.Favorite{Kind: favorites.KindStation, Title: "Groove Salad"}))
	assert.Equal(t, "Portishead", describe(&favorites.Favorite{Kind: favorites.KindArtist, Title: "Portishead"}))
}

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
	require.ErrorIs(t, err, errBadTarget)
}
