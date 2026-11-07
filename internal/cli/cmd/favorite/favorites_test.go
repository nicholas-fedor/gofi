// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"testing"

	"github.com/stretchr/testify/assert"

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
