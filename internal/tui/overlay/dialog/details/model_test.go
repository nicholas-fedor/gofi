// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	}, newDialog(&asked, time.Now).rows)

	bare := ask.DetailsMsg{Source: "Navidrome · music.home.lan", File: "", Track: catalog.Track{Title: "Angel"}}
	assert.Equal(t, []detailRow{{Label: "Source", Value: "Navidrome · music.home.lan"}}, newDialog(&bare, time.Now).rows)

	album := ask.DetailsMsg{Track: catalog.Track{Gain: audio.Gain{AlbumGain: 1.5, AlbumGainKnown: true}}}
	assert.Equal(t, []detailRow{{Label: "ReplayGain", Value: "album +1.5 dB"}}, newDialog(&album, time.Now).rows)
}

// TestRelease covers the dialog holding nothing to release.
func TestRelease(t *testing.T) {
	t.Parallel()

	asked := boardAsk()
	newDialog(&asked, time.Now).Release()
}

// TestLand covers the track's play counts adding their row after its source and before its file,
// and counts of another track or another message changing nothing.
func TestLand(t *testing.T) {
	t.Parallel()

	asked := boardAsk()
	now := time.Date(2026, time.December, 4, 22, 0, 0, 0, time.UTC)
	d := newDialog(&asked, func() time.Time { return now })
	before := len(d.rows)

	_, closed, ok := d.Land(countedMsg{ref: "other", gofi: catalog.PlayCount{Last: now, Count: 2}})
	assert.False(t, ok, "another track's counts")
	assert.False(t, closed)
	assert.Len(t, d.rows, before)

	_, _, ok = d.Land("other")
	assert.False(t, ok)

	_, _, ok = d.Land(countedMsg{ref: asked.Track.Ref, gofi: catalog.PlayCount{Last: now.Add(-time.Hour), Count: 12}})
	require.True(t, ok)
	require.Len(t, d.rows, before+1)
	assert.Equal(t, []string{"Source", "Plays", "File"}, []string{
		d.rows[before-2].Label, d.rows[before-1].Label, d.rows[before].Label,
	})
	assert.Equal(t, "12 · last played 1 h ago", d.rows[before-1].Value)
}
