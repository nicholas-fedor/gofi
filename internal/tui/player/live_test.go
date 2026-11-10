// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// stationStream returns what a station says about its stream: SomaFM Groove Salad's MP3
// stream at 128 kbps with ICY metadata.
//
// Returns:
//   - audio.Live: the stream.
func stationStream() audio.Live {
	return audio.Live{
		Name: "SomaFM: Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Format:   audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
		Variable: false, ICY: true,
	}
}

// stationState returns the playback state of the Radio board's station, streaming an hour and
// twelve minutes in. It carries what its stream says about itself.
//
// Returns:
//   - playback.State: the state.
func stationState() playback.State {
	return playback.State{
		StreamTitle: "Bonobo - Kerala",
		Queue: []queue.Entry{{Item: queue.Item{
			Source: source.RadioKey, Ref: "https://ice.somafm.com/groovesalad", Title: "SomaFM · Groove Salad",
		}, ID: 1}},
		Current: 1, Position: time.Hour + 12*time.Minute + 4*time.Second, Volume: 0.72,
		Status: playback.StatusPlaying, Stream: stationStream(),
	}
}

// TestStation covers the current station: its item as the queue holds it, and none for a track
// or nothing current.
func TestStation(t *testing.T) {
	t.Parallel()

	st := stationState()

	item, ok := stations.Current(&st)
	require.True(t, ok)
	assert.Equal(t, "SomaFM · Groove Salad", item.Title, "the station's name, not what is on air")

	track := designState()

	_, ok = stations.Current(&track)
	assert.False(t, ok)

	_, ok = stations.Current(&playback.State{})
	assert.False(t, ok)
}

// TestLiveStream covers the stream details the player shows:
//   - what the stream said.
//   - the queue item's codec and bitrate while the stream has said neither.
//   - nothing for a track.
func TestLiveStream(t *testing.T) {
	t.Parallel()

	st := stationState()

	stream, ok := liveStream(&st)
	require.True(t, ok)
	assert.Equal(t, stationStream(), stream)

	quiet := stationState()
	quiet.Stream = audio.Live{Description: "Ambient beats & grooves"}
	quiet.Queue[len(quiet.Queue)-1].Item.Format = audio.Format{Codec: "AAC", Bitrate: 64}

	stream, ok = liveStream(&quiet)
	require.True(t, ok)
	assert.Equal(t, audio.Format{Codec: "AAC", Bitrate: 64}, stream.Format, "the item's format stands in")
	assert.Equal(t, "Ambient beats & grooves", stream.Description)

	track := designState()

	stream, ok = liveStream(&track)
	assert.False(t, ok)
	assert.Equal(t, audio.Live{}, stream)
}

// TestDrawLiveRow covers the live row in narrower spans:
//   - the format is left out where it does not fit after a gap.
//   - the listening suffix is dropped next.
//   - nothing is drawn in a span too narrow for the badge.
func TestDrawLiveRow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := stationState()

	// tests lists a span width with the row it draws, without the blank cells after it.
	tests := []struct {
		want  string
		width int
	}{
		{want: " ● LIVE  1:12:04 listening  MP3 · 128 kbps · ICY", width: 48},
		{want: " ● LIVE  1:12:04 listening", width: 47},
		{want: " ● LIVE  1:12:04 listening", width: 26},
		{want: " ● LIVE  1:12:04", width: 25},
		{want: " ● LIVE  1:12:04", width: 16},
		{want: " ● LIVE", width: 15},
		{want: " ● LIVE", width: 8},
		{want: "", width: 7},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.width), func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(tt.width, 1, pal.Base)
			drawLiveRow(cv, 0, 0, tt.width, &st, pal)

			assert.Equal(t, tt.want, strings.TrimRight(cv.Plain(), " "))
		})
	}
}

// TestDrawLiveTimes covers the lowest player's times for a station. The listening time shows
// where it fits left of the controls. The badge, or the short badge, shows where it fits right
// of them.
func TestDrawLiveTimes(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := stationState()
	st.Position = 4*time.Minute + 12*time.Second

	// The controls span columns 21 to 39, with repeat last.
	tr := Transport{Center: 30, Row: 0, Gap: ModeGap, Boxed: false, Icons: false}
	controls := "  4:12" + strings.Repeat(" ", 15) + "⇄   ▏◀  ▐ ▌  ▶▕   ↻"

	// tests lists where the badge must end, with what the row holds after the controls.
	tests := []struct {
		after string
		end   int
	}{
		{after: "  ● LIVE ", end: 49},
		{after: "  LIVE ", end: 47},
		{after: "", end: 46},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.end), func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(tt.end, 1, pal.Base)
			drawTransport(cv, tr, &st, nil, testZones(), pal)
			drawLiveTimes(cv, tr, layout.Margin, tt.end, &st, pal)

			want := controls + tt.after

			assert.Equal(t, want+strings.Repeat(" ", tt.end-canvas.Width(want)), cv.Plain())
		})
	}

	long := stationState()
	cv := canvas.New(40, 1, pal.Base)
	drawLiveTimes(cv, Transport{Center: 18, Row: 0, Gap: ModeGap, Boxed: false, Icons: false}, layout.Margin, 40, &long, pal)
	assert.NotContains(t, cv.Plain(), "1:12:04", "a time that reaches the controls is left out")
}

// TestLiveReconnecting covers a station whose stream redials. The reconnecting mark takes the
// listening time's place, in the accent. Only the mark shows where the text does not fit.
func TestLiveReconnecting(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := stationState()
	st.Reconnecting = true

	for width, want := range map[int]string{
		48: " ● LIVE  ◐ reconnecting     MP3 · 128 kbps · ICY", 23: " ● LIVE  ◐ reconnecting", 22: " ● LIVE  ◐", 8: " ● LIVE",
	} {
		cv := canvas.New(width, 1, pal.Base)
		drawLiveRow(cv, 0, 0, width, &st, pal)
		assert.Equal(t, want, strings.TrimRight(cv.Plain(), " "), "width %d", width)
	}

	cv := canvas.New(48, 1, pal.Base)
	drawLiveRow(cv, 0, 0, 48, &st, pal)

	assert.Equal(t, pal.Accent, cv.StyleAt(9, 0), "the mark is in the accent")

	low := canvas.New(49, 1, pal.Base)
	tr := Transport{Center: 30, Row: 0, Gap: ModeGap, Boxed: false, Icons: false}
	drawLiveTimes(low, tr, layout.Margin, 49, &st, pal)
	assert.True(t, strings.HasPrefix(low.Plain(), "  ◐ reconnecting"), low.Plain())
}

// TestDrawLiveDescription covers the station's description right-aligned to its end, and none
// for a track or a span with no room.
func TestDrawLiveDescription(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := stationState()

	cv := canvas.New(60, 1, pal.Base)
	DrawLiveDescription(cv, 10, 60, 0, &st, pal)
	assert.Equal(t, strings.Repeat(" ", 37)+"Ambient beats & grooves", cv.Plain())
	assert.Equal(t, pal.Dim, cv.StyleAt(59, 0))

	track := designState()
	cv = canvas.New(60, 1, pal.Base)
	DrawLiveDescription(cv, 10, 60, 0, &track, pal)
	DrawLiveDescription(cv, 10, 10, 0, &st, pal)
	assert.Equal(t, strings.Repeat(" ", 60), cv.Plain())
}
