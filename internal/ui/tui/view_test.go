// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// TestNewView covers the state a model starts with: the Albums tab with no view in its place,
// the default sort orders, the Now playing view naming the audio output it was given, the Up
// next panel following the current entry, and the views that drive the model left for NewModel.
func TestNewView(t *testing.T) {
	t.Parallel()

	output := audio.Device{Backend: "null", Format: "float32", SampleRate: 44100}
	vw := newView(t.Context(), &Options{Output: output}, newSourceSet(t.Context(), nil))

	assert.Equal(t, tabAlbums, vw.tab)
	assert.Equal(t, newSortMenu(), vw.sort)
	assert.Equal(t, nowplaying.State{Output: output, Open: false}, vw.nowPlaying)
	assert.Equal(t, player.UpNextScroll{}, vw.upNext)
	assert.False(t, vw.searching)
	assert.Nil(t, vw.queue)
	assert.Nil(t, vw.artists)
	assert.Nil(t, vw.tracks)
	assert.Nil(t, vw.shelf.detail)
	assert.NotNil(t, vw.search)
	assert.NotNil(t, vw.shelf.albums)
}
