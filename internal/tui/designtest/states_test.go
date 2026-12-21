// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestState covers the design state, thirteen local tracks with the first playing.
func TestState(t *testing.T) {
	t.Parallel()

	st := State()

	require.Len(t, st.Queue, 13)
	assert.Equal(t, 0, st.Index())
	assert.Equal(t, "Dissolved Girl", st.Queue[0].Item.Title)
	assert.Equal(t, source.LocalKey, st.Queue[0].Item.Source)
	assert.Equal(t, MinSec(6, 5), st.Duration)
}

// TestHistoryState covers the history state, with five tracks played before Dissolved Girl and IDs
// counted again from one.
func TestHistoryState(t *testing.T) {
	t.Parallel()

	st := HistoryState()

	require.Len(t, st.Queue, 18)
	assert.Equal(t, 5, st.Index())
	assert.Equal(t, "Angel", st.Queue[0].Item.Title)
	assert.Equal(t, "Dissolved Girl", st.Queue[5].Item.Title)

	for i, entry := range st.Queue {
		assert.Equal(t, uint64(i+1), entry.ID)
	}
}

// TestServerState covers the server state, the history state with every track from the Navidrome
// server.
func TestServerState(t *testing.T) {
	t.Parallel()

	st := ServerState()

	require.Len(t, st.Queue, 18)

	for _, entry := range st.Queue {
		assert.Equal(t, ServerKey, entry.Item.Source)
	}
}

// TestQueueState covers the Queue board's state. It has eighteen entries whose IDs differ from
// their positions, with Dissolved Girl playing and the favorites among them.
func TestQueueState(t *testing.T) {
	t.Parallel()

	st := QueueState()

	require.Len(t, st.Queue, 18)
	assert.Equal(t, QueuePlaying, st.Index())
	assert.Equal(t, "Dissolved Girl", st.Queue[QueuePlaying].Item.Title)
	assert.Equal(t, "Black Milk", st.Queue[QueueCursor].Item.Title)
	assert.Equal(t, uint64(queueFirstID), st.Queue[0].ID)
	assert.Equal(t, ServerKey, st.Queue[0].Item.Source)

	titles := make([]string, 0, len(st.Queue))
	for _, entry := range st.Queue {
		titles = append(titles, entry.Item.Title)
	}

	assert.Subset(t, titles, QueueFavorites)
}

// TestNowPlayingState covers the Now playing board's track, with its format, its place on the
// album, and the album gain it plays at.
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

// TestScrobbleReport covers a report of the play on now, with ListenBrainz before Last.fm and both
// linked and on. It also covers the board's report sending the play to both.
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

	for _, service := range ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent).Services {
		assert.Equal(t, scrobble.PlaySent, service.Play)
	}
}
