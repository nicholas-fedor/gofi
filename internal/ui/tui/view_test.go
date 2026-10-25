// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// TestNewView covers the state a model starts with: the Albums tab with no view in its place,
// the default sort orders, the Now playing view naming the audio output it was given, the Up
// next panel following the current entry, and the views that drive the model left for newModel.
func TestNewView(t *testing.T) {
	t.Parallel()

	device := output.Device{Backend: "null", Format: "float32", SampleRate: 44100}
	vw := newView(&modelOptions{Output: device})

	assert.Equal(t, tabAlbums, vw.tab)
	assert.Equal(t, newSortMenu(), vw.sort)
	assert.Equal(t, nowplaying.State{Output: device, Open: false}, vw.nowPlaying)
	assert.Equal(t, player.UpNextScroll{}, vw.upNext)
	assert.Nil(t, vw.queue)
	assert.Nil(t, vw.artists)
	assert.Nil(t, vw.tracks)
	assert.Nil(t, vw.detail)
	assert.Nil(t, vw.search)
	assert.Nil(t, vw.albums)
}
