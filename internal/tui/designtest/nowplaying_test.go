// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
)

// TestNowPlayingState covers the Now playing board's track: its format, its place on the album
// and the album gain it plays at.
func TestNowPlayingState(t *testing.T) {
	t.Parallel()

	st := NowPlayingState()
	item, ok := st.NowPlaying()

	require.True(t, ok)
	assert.Equal(t, "Dissolved Girl", item.Title)
	assert.Equal(t, ServerKey, item.Source)
	assert.Equal(t, "FLAC", item.Format.Codec)
	assert.Equal(t, 6, item.Number)
	assert.Equal(t, 11, item.TrackCount)
	assert.Equal(t, replaygain.SourceAlbum, st.Gain.Source)
	assert.Equal(t, 44100, NowPlayingOutput.SampleRate)
}

// TestScrobbleReport covers a report of the play on now, with ListenBrainz before Last.fm and
// both linked and on. It also covers the board's report sending the play to both.
func TestScrobbleReport(t *testing.T) {
	t.Parallel()

	st := NowPlayingState()
	report := ScrobbleReport(&st, scrobble.PlayQueued, scrobble.PlayCounted)

	require.Len(t, report.Services, 2)
	assert.Equal(t, st.Current, report.Entry)
	assert.Equal(t, scrobble.ListenBrainz, report.Services[0].Service)
	assert.Equal(t, scrobble.PlayQueued, report.Services[0].Play)
	assert.Equal(t, scrobble.PlayCounted, report.Services[1].Play)
	assert.True(t, report.Services[1].Linked && report.Services[1].On)

	for _, service := range Scrobbled(&st).Services {
		assert.Equal(t, scrobble.PlaySent, service.Play)
	}
}
