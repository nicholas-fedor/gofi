// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestPlexReports covers a Plex server's play reports: the track is found once by its title
// and its file, now playing and the stop go out as timeline reports at the track's start, and
// a play as a scrobble of the track's rating key.
func TestPlexReports(t *testing.T) {
	t.Parallel()

	server, count := plexBrowser(t, [2]int{1, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "320")
	require.NoError(t, err)
	require.NotEmpty(t, tracks)

	play := &sources.Play{
		At: reportedAt, Ref: tracks[0].Ref, Title: tracks[0].Title, Position: 30 * time.Second, Length: time.Minute,
	}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))
	require.NoError(t, server.ReportStopped(ctx, play))

	assert.Equal(t, 1, count.calls("/hubs/search"), "the track is looked up once")
	assert.Equal(t, []string{
		"duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=playing&time=0",
		"duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=stopped&time=0",
	}, count.sent("/:/timeline"))
	assert.Equal(t, []string{"identifier=com.plexapp.plugins.library&key=330"}, count.sent("/:/scrobble"))
}

// TestPlexReportsUnknown covers a track no search by its title turns up with its file: every
// report is unknown and sends nothing to the timeline or the scrobble.
func TestPlexReportsUnknown(t *testing.T) {
	t.Parallel()

	server, count := plexBrowser(t, [2]int{1, 0})
	ctx := t.Context()
	play := &sources.Play{
		At: reportedAt, Ref: "/library/parts/999/1/file.flac", Title: "Track 3-0-1", Position: 0, Length: 0,
	}

	require.ErrorIs(t, server.ReportPlaying(ctx, play), sources.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlayed(ctx, play), sources.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportStopped(ctx, play), sources.ErrUnknownTrack)

	assert.Zero(t, count.calls("/:/timeline"))
	assert.Zero(t, count.calls("/:/scrobble"))
}
