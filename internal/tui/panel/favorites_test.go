// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestKeys covers the keys of albums and tracks, each appended after the keys so far.
func TestKeys(t *testing.T) {
	t.Parallel()

	album := catalog.Album{Source: source.LocalKey, Ref: "Air\x1fMoon Safari", Title: "Moon Safari"}
	track := catalog.Track{Source: source.LocalKey, Ref: "angel.flac", Title: "Angel"}
	first := favorites.StreamKey("https://groove.example/stream")

	keys := AlbumKeys([]favorites.Key{first}, slices.Values([]catalog.Album{album}))
	keys = TrackKeys(keys, slices.Values([]catalog.Track{track}))

	assert.Equal(t, []favorites.Key{
		first, favorites.AlbumKey(&album), favorites.TrackKey(source.LocalKey, "angel.flac"),
	}, keys)
}
