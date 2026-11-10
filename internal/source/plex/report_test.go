// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerReports covers a Plex server's play reports of a listed track, whose Ref is its
// rating key, so no search finds it. Now playing and the stop go out as timeline reports at the
// track's start. A play goes out as a scrobble of the track's rating key.
func TestServerReports(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{1, 0})
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "320")
	require.NoError(t, err)
	require.NotEmpty(t, tracks)

	play := &source.Play{
		At: reportedAt, Ref: tracks[0].Ref, Title: tracks[0].Title, Position: 30 * time.Second, Length: time.Minute,
	}

	require.NoError(t, server.ReportPlaying(ctx, play))
	require.NoError(t, server.ReportPlayed(ctx, play))
	require.NoError(t, server.ReportStopped(ctx, play))

	assert.Zero(t, count.calls("/hubs/search"), "the track needs no lookup")
	assert.Equal(t, []string{
		"duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=playing&time=0",
		"duration=60000&key=%2Flibrary%2Fmetadata%2F330&ratingKey=330&state=stopped&time=0",
	}, count.sent("/:/timeline"))
	assert.Equal(t, []string{"identifier=com.plexapp.plugins.library&key=330"}, count.sent("/:/scrobble"))
}

// TestServerReportsUnknown covers a track no search by its title turns up with its file: every
// report is unknown and sends nothing to the timeline or the scrobble.
func TestServerReportsUnknown(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{1, 0})
	ctx := t.Context()
	play := &source.Play{
		At: reportedAt, Ref: "/library/parts/999/1/file.flac", Title: "Track 3-0-1", Position: 0, Length: 0,
	}

	require.ErrorIs(t, server.ReportPlaying(ctx, play), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportPlayed(ctx, play), source.ErrUnknownTrack)
	require.ErrorIs(t, server.ReportStopped(ctx, play), source.ErrUnknownTrack)

	assert.Zero(t, count.calls("/:/timeline"))
	assert.Zero(t, count.calls("/:/scrobble"))
}

// TestServerArt covers an album's thumbnail, a track without one as no cover art, and a ref that
// is not a Plex key as a failure that sends no request.
func TestServerArt(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})

	checkArt(t, server, []artCase{
		{album: "320", want: plextest.Thumb("320"), wantType: "image/png"},
		{album: "330", wantErr: pms.ErrNotFound, noArt: true},
		{album: "../320", wantErr: pms.ErrBadKey, noArt: false},
	})
	assert.Equal(t, 2, count.calls("/library/metadata/320/thumb")+count.calls("/library/metadata/330/thumb"))
}

// TestCover covers turning a cover art download into a cover: the image, a missing item or an
// empty image as no cover art, and any other failure passed through as it is.
func TestCover(t *testing.T) {
	t.Parallel()

	body, mediaType, err := cover(httpx.Image{Type: "image/webp", Data: []byte("RIFF")}, nil)
	require.NoError(t, err)
	assert.Equal(t, "image/webp", mediaType)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "RIFF", string(data))

	for _, failure := range []error{pms.ErrNotFound, httpx.ErrEmptyImage} {
		_, _, err = cover(httpx.Image{Type: "", Data: nil}, failure)
		require.ErrorIs(t, err, source.ErrNoArt, failure.Error())
		require.ErrorIs(t, err, failure)
	}

	_, _, err = cover(httpx.Image{Type: "", Data: nil}, httpx.ErrNotImage)
	require.ErrorIs(t, err, httpx.ErrNotImage)
	require.NotErrorIs(t, err, source.ErrNoArt, "a page in place of an image is worth asking for again")
}
