// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestArtistsMarks covers the Artists view's marks: the keys it asks about, its artists, the
// picked artist's albums and the picked album's tracks, and the favorite's mark in each column's
// marker cell, in the accent, or in the selection's text on the cursor row of the column in focus,
// with the playing marker winning on the playing track.
func TestArtistsMarks(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	keys := s.favoriteKeys(nil)

	artists, albums := slices.Collect(s.artists.all()), slices.Collect(s.albums.all())
	assert.Len(t, keys, len(artists)+len(albums)+len(s.tracks))

	marks := &favoriteMarks{}
	for _, key := range keys {
		if key.Kind != favorites.KindTrack || strings.HasSuffix(key.Ref, "06") {
			marks.set(key, true)
		}
	}

	pal := gofiPalette(t)
	st := playback.State{
		Queue: []playback.Entry{{Item: s.tracks[5].Item(), ID: 1}}, Current: 1, Status: playback.StatusPlaying,
	}

	cv := artistsCanvasWith(t, s, &st, marks)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, rows[3], "│*Blue Lines")
	assert.Contains(t, rows[5], "│*Mezzanine")
	assert.Contains(t, rows[8], "│▶ 6")
	mark := len([]rune(rows[5][:strings.Index(rows[5], "*Mezzanine")]))
	assert.Equal(t, pal.style(theme.SelectionFg, theme.SelectionBg, false), cv.StyleAt(mark, 5),
		"the cursor row of the column in focus marks in the selection's text")

	assert.False(t, s.favored(artistsPane(9), 0, marks))
	assert.False(t, s.favored(artistsPaneTracks, len(s.tracks), marks))
	assert.Equal(t, pal.style(theme.Accent, theme.SurfaceAlt, false), artistsMarkStyle(artistsTrail, pal))
	assert.Equal(t, pal.style(theme.Accent, theme.Background, false), artistsMarkStyle(artistsPlain, pal))
}
