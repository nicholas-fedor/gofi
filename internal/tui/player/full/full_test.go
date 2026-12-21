// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package full

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// TestNowPlayingArtZone covers the cover art of the Now playing panel opening the Now playing view,
// over the whole art below the panel's border, 8 cells wide and 4 rows high.
func TestNowPlayingArtZone(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	pal := designtest.Palette(t)
	cv := canvas.New(120, 36, pal.Base)

	Draw(cv, &player.Playing{State: &st, Icons: nil, Cover: nil, Source: player.SourceName{}, Mark: "", Cursor: 0}, pal)

	zone, found := cv.Zones().At(artCol, 31)
	require.True(t, found)
	want := layout.Rect{Col: 2, Row: 31, Width: 8, Height: 4}
	assert.Equal(t, canvas.Zone{Tag: player.NowViewZone{}, Cells: want}, zone)
}

// TestTrackFormat covers the format the Now playing panel names after the source. It gives the
// codec, the bit depth, and the sample rate without the bitrate. A station or another live stream
// has none, and neither has the panel without a current track.
func TestTrackFormat(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	st.Queue[0].Item.Format = audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2400}
	assert.Equal(t, "FLAC · 24-bit · 96 kHz", trackFormat(&st))

	live := st
	live.Stream = audio.Live{Name: "FIP", Genre: "", Description: "", Format: audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 48000, Bitrate: 128}, Variable: false}
	assert.Empty(t, trackFormat(&live))

	assert.Empty(t, trackFormat(&playback.State{}))
}
