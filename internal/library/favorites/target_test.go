// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestResolve covers what a target names: a station by its name, whatever the queue holds, the
// queue's current item or its album, and nothing with no current item.
func TestResolve(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	_, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	queue := playback.Saved{Items: []playback.Item{song("Angel"), song("Teardrop")}, Order: []int{0, 1}, Current: 1}

	fav, err := lib.Resolve(ctx, &playback.Saved{Current: -1}, Target{Station: "Groove Salad", Kind: KindStation})
	require.NoError(t, err)
	assert.Equal(t, KindStation, fav.Kind)
	assert.Equal(t, "Groove Salad", fav.Title)

	fav, err = lib.Resolve(ctx, &queue, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.Equal(t, "Teardrop", fav.Title)

	fav, err = lib.Resolve(ctx, &queue, Target{Station: "", Kind: KindAlbum})
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum}, fav.Key())

	_, err = lib.Resolve(ctx, &playback.Saved{Current: -1}, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, playlists.ErrNothingPlaying)
}
