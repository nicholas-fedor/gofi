// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// boardAsk returns the ask of the track details board: Dissolved Girl of the local files, with
// every detail known.
//
// Returns:
//   - ask.DetailsMsg: the ask.
func boardAsk() ask.DetailsMsg {
	return ask.DetailsMsg{
		Source: "Local", File: "/music/Massive Attack/Mezzanine/06 Dissolved Girl.flac",
		Track: catalog.Track{
			Source: "local", Ref: "/music/Massive Attack/Mezzanine/06 Dissolved Girl.flac", Title: "Dissolved Girl",
			Artist: "Massive Attack", Album: "Mezzanine", Genre: "Trip hop", Year: 1998, Disc: 1, Number: 6,
			Duration: 6*time.Minute + 5*time.Second,
			Format:   audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0},
			Gain: audio.Gain{
				TrackGain: -7.1, AlbumGain: -6.8, TrackGainKnown: true, AlbumGainKnown: true,
			},
		},
	}
}

// TestNew covers the rows of a track's details:
//   - every detail of a track that has them, in the board's order.
//   - only the details a track has, so a stream of a server shows its source alone.
//   - the album gain alone where the tags give no track gain.
func TestNew(t *testing.T) {
	t.Parallel()

	asked := boardAsk()

	assert.Equal(t, []detailRow{
		{Label: "Artist", Value: "Massive Attack"},
		{Label: "Album", Value: "Mezzanine"},
		{Label: "Year", Value: "1998"},
		{Label: "Genre", Value: "Trip hop"},
		{Label: "Track", Value: "disc 1 · track 6"},
		{Label: "Length", Value: "6:05"},
		{Label: "Format", Value: "FLAC · 16-bit · 44.1 kHz"},
		{Label: "ReplayGain", Value: "track −7.1 dB · album −6.8 dB"},
		{Label: "Source", Value: "Local"},
		{Label: "File", Value: "/music/Massive Attack/Mezzanine/06 Dissolved Girl.flac"},
	}, newDialog(&asked).rows)

	bare := ask.DetailsMsg{Source: "Navidrome · music.home.lan", File: "", Track: catalog.Track{Title: "Angel"}}
	assert.Equal(t, []detailRow{{Label: "Source", Value: "Navidrome · music.home.lan"}}, newDialog(&bare).rows)

	album := ask.DetailsMsg{Track: catalog.Track{Gain: audio.Gain{AlbumGain: 1.5, AlbumGainKnown: true}}}
	assert.Equal(t, []detailRow{{Label: "ReplayGain", Value: "album +1.5 dB"}}, newDialog(&album).rows)
}

// TestLand covers the dialog taking no outcome, since it makes no call.
func TestLand(t *testing.T) {
	t.Parallel()

	asked := boardAsk()
	d := newDialog(&asked)

	cmd, closed, ok := d.Land(nil)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.False(t, ok)

	d.Release()
}
